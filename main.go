package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Project struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OwnerID     int64  `json:"owner_id"`
	OwnerName   string `json:"owner_name"`
	CreatedAt   string `json:"created_at"`
}

type ProjectMember struct {
	ID       int64  `json:"id"`
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
}

type Workflow struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"project_id"`
	Name       string `json:"name"`
	Color      string `json:"color"`
	OrderIndex int    `json:"order_index"`
}

type Task struct {
	ID          int64    `json:"id"`
	ProjectID   int64    `json:"project_id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Priority    int      `json:"priority"`
	DueDate     string   `json:"due_date"`
	AssigneeID  int64    `json:"assignee_id"`
	Assignee    string   `json:"assignee"`
	ReporterID  int64    `json:"reporter_id"`
	Reporter    string   `json:"reporter"`
	ParentID    int64    `json:"parent_id"`
	WorkflowID  int64    `json:"workflow_id"`
	Workflow    string   `json:"workflow"`
	Color       string   `json:"color"`
	CreatedAt   string   `json:"created_at"`
	Subtasks    []*Task  `json:"subtasks,omitempty"`
	Comments    []*Comment `json:"comments,omitempty"`
}

type Comment struct {
	ID             int64  `json:"id"`
	TaskID         int64  `json:"task_id"`
	UserID         int64  `json:"user_id"`
	Username       string `json:"username"`
	Content        string `json:"content"`
	AttachmentURL  string `json:"attachment_url"`
	CreatedAt      string `json:"created_at"`
}

type UserStat struct {
	UserID      int64  `json:"user_id"`
	Username    string `json:"username"`
	TaskCount   int    `json:"task_count"`
}

var db *sql.DB
var sessions = make(map[string]int64)

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./taskflow.db")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	initDB()

	http.HandleFunc("/", authRequired(handleIndex))
	http.HandleFunc("/login", handleLogin)
	http.HandleFunc("/logout", handleLogout)
	http.HandleFunc("/register", handleRegister)

	http.HandleFunc("/api/projects", authRequired(handleProjects))
	http.HandleFunc("/api/projects/", authRequired(handleProjectDetail))
	http.HandleFunc("/api/projects/members/", authRequired(handleProjectMembers))
	http.HandleFunc("/api/users", authRequired(handleUsers))
	http.HandleFunc("/api/workflows/", authRequired(handleWorkflows))

	http.HandleFunc("/api/tasks", authRequired(handleTasks))
	http.HandleFunc("/api/tasks/", authRequired(handleTaskDetail))
	http.HandleFunc("/api/comments/", authRequired(handleComments))

	http.HandleFunc("/api/my-tasks", authRequired(handleMyTasks))
	http.HandleFunc("/api/stats", authRequired(handleStats))

	fmt.Println("Server starting on :8080")
	http.ListenAndServe(":8080", nil)
}

func initDB() {
	sqlStmt := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS projects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		description TEXT,
		owner_id INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (owner_id) REFERENCES users(id)
	);

	CREATE TABLE IF NOT EXISTS project_members (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id INTEGER NOT NULL,
		user_id INTEGER NOT NULL,
		joined_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (project_id) REFERENCES projects(id),
		FOREIGN KEY (user_id) REFERENCES users(id),
		UNIQUE(project_id, user_id)
	);

	CREATE TABLE IF NOT EXISTS workflows (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id INTEGER NOT NULL,
		name TEXT NOT NULL,
		color TEXT DEFAULT '#6b7280',
		order_index INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY (project_id) REFERENCES projects(id)
	);

	CREATE TABLE IF NOT EXISTS tasks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		description TEXT,
		priority INTEGER NOT NULL DEFAULT 2,
		due_date DATE,
		assignee_id INTEGER,
		reporter_id INTEGER NOT NULL,
		parent_id INTEGER DEFAULT 0,
		workflow_id INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (project_id) REFERENCES projects(id),
		FOREIGN KEY (assignee_id) REFERENCES users(id),
		FOREIGN KEY (reporter_id) REFERENCES users(id),
		FOREIGN KEY (workflow_id) REFERENCES workflows(id)
	);

	CREATE TABLE IF NOT EXISTS comments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		task_id INTEGER NOT NULL,
		user_id INTEGER NOT NULL,
		content TEXT NOT NULL,
		attachment_url TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (task_id) REFERENCES tasks(id),
		FOREIGN KEY (user_id) REFERENCES users(id)
	);

	CREATE TABLE IF NOT EXISTS task_status_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		task_id INTEGER NOT NULL,
		user_id INTEGER NOT NULL,
		old_workflow_id INTEGER,
		new_workflow_id INTEGER NOT NULL,
		old_workflow_name TEXT,
		new_workflow_name TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (task_id) REFERENCES tasks(id),
		FOREIGN KEY (user_id) REFERENCES users(id),
		FOREIGN KEY (old_workflow_id) REFERENCES workflows(id),
		FOREIGN KEY (new_workflow_id) REFERENCES workflows(id)
	);
	`
	_, err := db.Exec(sqlStmt)
	if err != nil {
		panic(err)
	}

	var count int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if count == 0 {
		db.Exec("INSERT INTO users (username, password) VALUES (?, ?)", "admin", hashPassword("admin123"))
		db.Exec("INSERT INTO users (username, password) VALUES (?, ?)", "alice", hashPassword("123456"))
		db.Exec("INSERT INTO users (username, password) VALUES (?, ?)", "bob", hashPassword("123456"))

		db.Exec("INSERT INTO projects (name, description, owner_id) VALUES (?, ?, ?)",
			"示例项目", "这是一个演示项目，展示系统功能", 1)

		defaultWorkflows := []struct {
			name  string
			color string
			order int
		}{
			{"待处理", "#6b7280", 0},
			{"进行中", "#3b82f6", 1},
			{"待审核", "#f59e0b", 2},
			{"完成", "#10b981", 3},
		}
		for _, wf := range defaultWorkflows {
			db.Exec("INSERT INTO workflows (project_id, name, color, order_index) VALUES (?, ?, ?, ?)",
				1, wf.name, wf.color, wf.order)
		}

		db.Exec("INSERT INTO project_members (project_id, user_id) VALUES (?, ?)", 1, 1)
		db.Exec("INSERT INTO project_members (project_id, user_id) VALUES (?, ?)", 1, 2)
		db.Exec("INSERT INTO project_members (project_id, user_id) VALUES (?, ?)", 1, 3)

		db.Exec(`INSERT INTO tasks (project_id, title, description, priority, due_date, assignee_id, reporter_id, workflow_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			1, "设计系统架构", "完成整体架构设计文档", 3, time.Now().AddDate(0, 0, 7).Format("2006-01-02"), 2, 1, 2)

		db.Exec(`INSERT INTO tasks (project_id, title, description, priority, due_date, assignee_id, reporter_id, workflow_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			1, "编写测试用例", "覆盖核心功能的单元测试", 2, time.Now().AddDate(0, 0, 14).Format("2006-01-02"), 3, 1, 1)

		db.Exec(`INSERT INTO tasks (project_id, title, description, priority, due_date, assignee_id, reporter_id, workflow_id, parent_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			1, "API接口测试", "测试所有REST API接口", 1, time.Now().AddDate(0, 0, 10).Format("2006-01-02"), 3, 1, 1, 2)
	}
}

func hashPassword(pwd string) string {
	h := sha256.Sum256([]byte(pwd))
	return fmt.Sprintf("%x", h)
}

func getSessionUser(r *http.Request) int64 {
	cookie, err := r.Cookie("session")
	if err != nil {
		return 0
	}
	return sessions[cookie.Value]
}

func authRequired(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if getSessionUser(r) == 0 {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{"error": "未登录"})
				return
			}
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		handler(w, r)
	}
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		tmpl, _ := template.ParseFiles("templates/login.html")
		tmpl.Execute(w, nil)
		return
	}

	var data struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	json.NewDecoder(r.Body).Decode(&data)

	var userID int64
	var hashedPwd string
	err := db.QueryRow("SELECT id, password FROM users WHERE username = ?", data.Username).Scan(&userID, &hashedPwd)
	if err != nil || hashedPwd != hashPassword(data.Password) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "用户名或密码错误"})
		return
	}

	sessionID := fmt.Sprintf("%s-%d", data.Username, time.Now().UnixNano())
	sessions[sessionID] = userID
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    sessionID,
		Path:     "/",
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
	})

	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "user_id": userID, "username": data.Username})
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session")
	if err == nil {
		delete(sessions, cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:   "session",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

func handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var data struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	json.NewDecoder(r.Body).Decode(&data)

	result, err := db.Exec("INSERT INTO users (username, password) VALUES (?, ?)",
		data.Username, hashPassword(data.Password))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "用户名已存在"})
		return
	}

	userID, _ := result.LastInsertId()
	sessionID := fmt.Sprintf("%s-%d", data.Username, time.Now().UnixNano())
	sessions[sessionID] = userID
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    sessionID,
		Path:     "/",
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
	})

	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "user_id": userID})
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	userID := getSessionUser(r)
	var username string
	db.QueryRow("SELECT username FROM users WHERE id = ?", userID).Scan(&username)

	tmpl, _ := template.ParseFiles("templates/index.html")
	tmpl.Execute(w, map[string]interface{}{
		"UserID":   userID,
		"Username": username,
	})
}

func handleProjects(w http.ResponseWriter, r *http.Request) {
	userID := getSessionUser(r)

	if r.Method == "POST" {
		var data struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		json.NewDecoder(r.Body).Decode(&data)

		tx, _ := db.Begin()
		result, _ := tx.Exec("INSERT INTO projects (name, description, owner_id) VALUES (?, ?, ?)",
			data.Name, data.Description, userID)
		projectID, _ := result.LastInsertId()

		defaultWorkflows := []struct {
			name  string
			color string
			order int
		}{
			{"待处理", "#6b7280", 0},
			{"进行中", "#3b82f6", 1},
			{"待审核", "#f59e0b", 2},
			{"完成", "#10b981", 3},
		}
		for _, wf := range defaultWorkflows {
			tx.Exec("INSERT INTO workflows (project_id, name, color, order_index) VALUES (?, ?, ?, ?)",
				projectID, wf.name, wf.color, wf.order)
		}

		tx.Exec("INSERT INTO project_members (project_id, user_id) VALUES (?, ?)", projectID, userID)
		tx.Commit()

		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "id": projectID})
		return
	}

	rows, _ := db.Query(`
		SELECT p.id, p.name, p.description, p.owner_id, u.username, p.created_at
		FROM projects p
		JOIN users u ON p.owner_id = u.id
		JOIN project_members pm ON p.id = pm.project_id
		WHERE pm.user_id = ?
		ORDER BY p.created_at DESC
	`, userID)
	defer rows.Close()

	var projects []Project
	for rows.Next() {
		var p Project
		rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.CreatedAt)
		projects = append(projects, p)
	}
	json.NewEncoder(w).Encode(projects)
}

func handleProjectDetail(w http.ResponseWriter, r *http.Request) {
	projectID, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/projects/"), 10, 64)
	userID := getSessionUser(r)

	if !isProjectMember(projectID, userID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	if r.Method == "PUT" {
		var data struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		json.NewDecoder(r.Body).Decode(&data)
		db.Exec("UPDATE projects SET name = ?, description = ? WHERE id = ?",
			data.Name, data.Description, projectID)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	if r.Method == "DELETE" {
		var ownerID int64
		db.QueryRow("SELECT owner_id FROM projects WHERE id = ?", projectID).Scan(&ownerID)
		if ownerID != userID {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		db.Exec("DELETE FROM projects WHERE id = ?", projectID)
		db.Exec("DELETE FROM project_members WHERE project_id = ?", projectID)
		db.Exec("DELETE FROM workflows WHERE project_id = ?", projectID)
		db.Exec("DELETE FROM comments WHERE task_id IN (SELECT id FROM tasks WHERE project_id = ?)", projectID)
		db.Exec("DELETE FROM tasks WHERE project_id = ?", projectID)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	var p Project
	db.QueryRow(`
		SELECT p.id, p.name, p.description, p.owner_id, u.username, p.created_at
		FROM projects p JOIN users u ON p.owner_id = u.id WHERE p.id = ?
	`, projectID).Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.CreatedAt)
	json.NewEncoder(w).Encode(p)
}

func handleProjectMembers(w http.ResponseWriter, r *http.Request) {
	projectID, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/projects/members/"), 10, 64)
	userID := getSessionUser(r)

	if !isProjectMember(projectID, userID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	if r.Method == "POST" {
		var data struct {
			Username string `json:"username"`
		}
		json.NewDecoder(r.Body).Decode(&data)

		var inviteeID int64
		err := db.QueryRow("SELECT id FROM users WHERE username = ?", data.Username).Scan(&inviteeID)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "用户不存在"})
			return
		}

		_, err = db.Exec("INSERT INTO project_members (project_id, user_id) VALUES (?, ?)", projectID, inviteeID)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "用户已是项目成员"})
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	if r.Method == "DELETE" {
		parts := strings.Split(r.URL.Path, "/")
		memberID, _ := strconv.ParseInt(parts[len(parts)-1], 10, 64)
		var ownerID int64
		db.QueryRow("SELECT owner_id FROM projects WHERE id = ?", projectID).Scan(&ownerID)
		if ownerID != userID {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if memberID == ownerID {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "不能移除项目创建者"})
			return
		}
		db.Exec("DELETE FROM project_members WHERE project_id = ? AND user_id = ?", projectID, memberID)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	rows, _ := db.Query(`
		SELECT pm.id, pm.user_id, u.username
		FROM project_members pm JOIN users u ON pm.user_id = u.id
		WHERE pm.project_id = ?
	`, projectID)
	defer rows.Close()

	var members []ProjectMember
	for rows.Next() {
		var m ProjectMember
		rows.Scan(&m.ID, &m.UserID, &m.Username)
		members = append(members, m)
	}
	json.NewEncoder(w).Encode(members)
}

func handleUsers(w http.ResponseWriter, r *http.Request) {
	rows, _ := db.Query("SELECT id, username FROM users ORDER BY username")
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		rows.Scan(&u.ID, &u.Username)
		users = append(users, u)
	}
	json.NewEncoder(w).Encode(users)
}

func handleWorkflows(w http.ResponseWriter, r *http.Request) {
	projectID, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/workflows/"), 10, 64)
	userID := getSessionUser(r)

	if !isProjectMember(projectID, userID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	if r.Method == "POST" {
		var data struct {
			Name  string `json:"name"`
			Color string `json:"color"`
		}
		json.NewDecoder(r.Body).Decode(&data)
		var maxOrder int
		db.QueryRow("SELECT COALESCE(MAX(order_index), -1) FROM workflows WHERE project_id = ?", projectID).Scan(&maxOrder)
		result, _ := db.Exec("INSERT INTO workflows (project_id, name, color, order_index) VALUES (?, ?, ?, ?)",
			projectID, data.Name, data.Color, maxOrder+1)
		id, _ := result.LastInsertId()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "id": id})
		return
	}

	if r.Method == "PUT" {
		parts := strings.Split(r.URL.Path, "/")
		wfID, _ := strconv.ParseInt(parts[len(parts)-1], 10, 64)
		var data struct {
			Name       string `json:"name"`
			Color      string `json:"color"`
			OrderIndex int    `json:"order_index"`
		}
		json.NewDecoder(r.Body).Decode(&data)
		db.Exec("UPDATE workflows SET name = ?, color = ?, order_index = ? WHERE id = ?",
			data.Name, data.Color, data.OrderIndex, wfID)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	if r.Method == "DELETE" {
		parts := strings.Split(r.URL.Path, "/")
		wfID, _ := strconv.ParseInt(parts[len(parts)-1], 10, 64)
		var count int
		db.QueryRow("SELECT COUNT(*) FROM tasks WHERE workflow_id = ?", wfID).Scan(&count)
		if count > 0 {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "该状态下还有任务"})
			return
		}
		db.Exec("DELETE FROM workflows WHERE id = ?", wfID)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	rows, _ := db.Query(`
		SELECT id, project_id, name, color, order_index
		FROM workflows WHERE project_id = ? ORDER BY order_index
	`, projectID)
	defer rows.Close()

	var workflows []Workflow
	for rows.Next() {
		var wf Workflow
		rows.Scan(&wf.ID, &wf.ProjectID, &wf.Name, &wf.Color, &wf.OrderIndex)
		workflows = append(workflows, wf)
	}
	json.NewEncoder(w).Encode(workflows)
}

func handleTasks(w http.ResponseWriter, r *http.Request) {
	userID := getSessionUser(r)

	if r.Method == "POST" {
		var data struct {
			ProjectID   int64  `json:"project_id"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Priority    int    `json:"priority"`
			DueDate     string `json:"due_date"`
			AssigneeID  int64  `json:"assignee_id"`
			ParentID    int64  `json:"parent_id"`
			WorkflowID  int64  `json:"workflow_id"`
		}
		json.NewDecoder(r.Body).Decode(&data)

		if !isProjectMember(data.ProjectID, userID) {
			w.WriteHeader(http.StatusForbidden)
			return
		}

		if data.WorkflowID == 0 {
			db.QueryRow("SELECT id FROM workflows WHERE project_id = ? ORDER BY order_index LIMIT 1",
				data.ProjectID).Scan(&data.WorkflowID)
		}

		result, _ := db.Exec(`
			INSERT INTO tasks (project_id, title, description, priority, due_date, assignee_id, reporter_id, parent_id, workflow_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, data.ProjectID, data.Title, data.Description, data.Priority, data.DueDate,
			data.AssigneeID, userID, data.ParentID, data.WorkflowID)

		id, _ := result.LastInsertId()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "id": id})
		return
	}

	projectID, _ := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
	if projectID > 0 && !isProjectMember(projectID, userID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	var rows *sql.Rows
	if projectID > 0 {
		rows, _ = db.Query(`
			SELECT t.id, t.project_id, t.title, t.description, t.priority, t.due_date,
			       t.assignee_id, COALESCE(a.username, ''), t.reporter_id, r.username,
			       t.parent_id, t.workflow_id, w.name, w.color, t.created_at
			FROM tasks t
			LEFT JOIN users a ON t.assignee_id = a.id
			JOIN users r ON t.reporter_id = r.id
			JOIN workflows w ON t.workflow_id = w.id
			WHERE t.project_id = ? AND t.parent_id = 0
			ORDER BY t.created_at DESC
		`, projectID)
	} else {
		rows, _ = db.Query(`
			SELECT t.id, t.project_id, t.title, t.description, t.priority, t.due_date,
			       t.assignee_id, COALESCE(a.username, ''), t.reporter_id, r.username,
			       t.parent_id, t.workflow_id, w.name, w.color, t.created_at
			FROM tasks t
			LEFT JOIN users a ON t.assignee_id = a.id
			JOIN users r ON t.reporter_id = r.id
			JOIN workflows w ON t.workflow_id = w.id
			WHERE t.parent_id = 0
			ORDER BY t.created_at DESC
		`)
	}
	defer rows.Close()

	var tasks []*Task
	taskMap := make(map[int64]*Task)
	for rows.Next() {
		var t Task
		var dueDate sql.NullString
		var assigneeID sql.NullInt64
		rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Priority, &dueDate,
			&assigneeID, &t.Assignee, &t.ReporterID, &t.Reporter, &t.ParentID,
			&t.WorkflowID, &t.Workflow, &t.Color, &t.CreatedAt)
		if dueDate.Valid {
			t.DueDate = dueDate.String
		}
		if assigneeID.Valid {
			t.AssigneeID = assigneeID.Int64
		}
		tasks = append(tasks, &t)
		taskMap[t.ID] = &t
	}

	subtaskRows, _ := db.Query(`
		SELECT t.id, t.project_id, t.title, t.description, t.priority, t.due_date,
		       t.assignee_id, COALESCE(a.username, ''), t.reporter_id, r.username,
		       t.parent_id, t.workflow_id, w.name, w.color, t.created_at
		FROM tasks t
		LEFT JOIN users a ON t.assignee_id = a.id
		JOIN users r ON t.reporter_id = r.id
		JOIN workflows w ON t.workflow_id = w.id
		WHERE t.parent_id > 0
		ORDER BY t.created_at DESC
	`)
	defer subtaskRows.Close()

	for subtaskRows.Next() {
		var t Task
		var dueDate sql.NullString
		var assigneeID sql.NullInt64
		subtaskRows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Priority, &dueDate,
			&assigneeID, &t.Assignee, &t.ReporterID, &t.Reporter, &t.ParentID,
			&t.WorkflowID, &t.Workflow, &t.Color, &t.CreatedAt)
		if dueDate.Valid {
			t.DueDate = dueDate.String
		}
		if assigneeID.Valid {
			t.AssigneeID = assigneeID.Int64
		}
		if parent, ok := taskMap[t.ParentID]; ok {
			parent.Subtasks = append(parent.Subtasks, &t)
		}
	}

	json.NewEncoder(w).Encode(tasks)
}

func handleTaskDetail(w http.ResponseWriter, r *http.Request) {
	taskID, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/tasks/"), 10, 64)
	userID := getSessionUser(r)

	var projectID int64
	db.QueryRow("SELECT project_id FROM tasks WHERE id = ?", taskID).Scan(&projectID)
	if !isProjectMember(projectID, userID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	if r.Method == "PUT" {
		var data struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			Priority    int    `json:"priority"`
			DueDate     string `json:"due_date"`
			AssigneeID  int64  `json:"assignee_id"`
			WorkflowID  int64  `json:"workflow_id"`
		}
		json.NewDecoder(r.Body).Decode(&data)

		tx, err := db.Begin()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		var currentWorkflowID int64
		var parentID int64
		err = tx.QueryRow("SELECT workflow_id, parent_id FROM tasks WHERE id = ?", taskID).Scan(&currentWorkflowID, &parentID)
		if err != nil {
			tx.Rollback()
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "任务不存在"})
			return
		}

		if data.WorkflowID != currentWorkflowID {
			var currentWfName, newWfName string
			var currentWfOrder, newWfOrder int
			var maxOrder int

			err = tx.QueryRow(`
				SELECT w.name, w.order_index,
				       (SELECT COALESCE(MAX(order_index), 0) FROM workflows WHERE project_id = ?)
				FROM workflows w WHERE w.id = ?
			`, projectID, currentWorkflowID).Scan(&currentWfName, &currentWfOrder, &maxOrder)
			if err != nil {
				tx.Rollback()
				w.WriteHeader(http.StatusInternalServerError)
				return
			}

			err = tx.QueryRow("SELECT name, order_index FROM workflows WHERE id = ? AND project_id = ?",
				data.WorkflowID, projectID).Scan(&newWfName, &newWfOrder)
			if err != nil {
				tx.Rollback()
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "无效的工作流状态"})
				return
			}

			if newWfOrder == maxOrder && parentID == 0 {
				var incompleteSubtasks int
				err = tx.QueryRow(`
					SELECT COUNT(*) FROM tasks
					WHERE parent_id = ? AND workflow_id != (
						SELECT id FROM workflows WHERE project_id = ? AND order_index = ?
					)
				`, taskID, projectID, maxOrder).Scan(&incompleteSubtasks)
				if err != nil {
					tx.Rollback()
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				if incompleteSubtasks > 0 {
					tx.Rollback()
					w.WriteHeader(http.StatusBadRequest)
					json.NewEncoder(w).Encode(map[string]string{
						"error": fmt.Sprintf("还有%d个子任务未完成", incompleteSubtasks),
					})
					return
				}
			}

			_, err = tx.Exec(`
				INSERT INTO task_status_logs (task_id, user_id, old_workflow_id, new_workflow_id,
					old_workflow_name, new_workflow_name)
				VALUES (?, ?, ?, ?, ?, ?)
			`, taskID, userID, currentWorkflowID, data.WorkflowID, currentWfName, newWfName)
			if err != nil {
				tx.Rollback()
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}

		_, err = tx.Exec(`
			UPDATE tasks SET title = ?, description = ?, priority = ?, due_date = ?,
			assignee_id = ?, workflow_id = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?
		`, data.Title, data.Description, data.Priority, data.DueDate, data.AssigneeID, data.WorkflowID, taskID)
		if err != nil {
			tx.Rollback()
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		tx.Commit()
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	if r.Method == "DELETE" {
		db.Exec("DELETE FROM comments WHERE task_id = ?", taskID)
		db.Exec("DELETE FROM tasks WHERE parent_id = ?", taskID)
		db.Exec("DELETE FROM tasks WHERE id = ?", taskID)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}

	var t Task
	var dueDate sql.NullString
	var assigneeID sql.NullInt64
	db.QueryRow(`
		SELECT t.id, t.project_id, t.title, t.description, t.priority, t.due_date,
		       t.assignee_id, COALESCE(a.username, ''), t.reporter_id, r.username,
		       t.parent_id, t.workflow_id, w.name, w.color, t.created_at
		FROM tasks t
		LEFT JOIN users a ON t.assignee_id = a.id
		JOIN users r ON t.reporter_id = r.id
		JOIN workflows w ON t.workflow_id = w.id
		WHERE t.id = ?
	`, taskID).Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Priority, &dueDate,
		&assigneeID, &t.Assignee, &t.ReporterID, &t.Reporter, &t.ParentID,
		&t.WorkflowID, &t.Workflow, &t.Color, &t.CreatedAt)
	if dueDate.Valid {
		t.DueDate = dueDate.String
	}
	if assigneeID.Valid {
		t.AssigneeID = assigneeID.Int64
	}

	commentRows, _ := db.Query(`
		SELECT c.id, c.task_id, c.user_id, u.username, c.content, c.attachment_url, c.created_at
		FROM comments c JOIN users u ON c.user_id = u.id
		WHERE c.task_id = ? ORDER BY c.created_at DESC
	`, taskID)
	defer commentRows.Close()

	for commentRows.Next() {
		var c Comment
		var attURL sql.NullString
		commentRows.Scan(&c.ID, &c.TaskID, &c.UserID, &c.Username, &c.Content, &attURL, &c.CreatedAt)
		if attURL.Valid {
			c.AttachmentURL = attURL.String
		}
		t.Comments = append(t.Comments, &c)
	}

	json.NewEncoder(w).Encode(t)
}

func handleComments(w http.ResponseWriter, r *http.Request) {
	taskID, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/comments/"), 10, 64)
	userID := getSessionUser(r)

	var projectID int64
	db.QueryRow("SELECT project_id FROM tasks WHERE id = ?", taskID).Scan(&projectID)
	if !isProjectMember(projectID, userID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	if r.Method == "POST" {
		var data struct {
			Content       string `json:"content"`
			AttachmentURL string `json:"attachment_url"`
		}
		json.NewDecoder(r.Body).Decode(&data)
		result, _ := db.Exec(`
			INSERT INTO comments (task_id, user_id, content, attachment_url)
			VALUES (?, ?, ?, ?)
		`, taskID, userID, data.Content, data.AttachmentURL)
		id, _ := result.LastInsertId()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "id": id})
		return
	}

	if r.Method == "DELETE" {
		parts := strings.Split(r.URL.Path, "/")
		commentID, _ := strconv.ParseInt(parts[len(parts)-1], 10, 64)
		var commentUserID int64
		db.QueryRow("SELECT user_id FROM comments WHERE id = ?", commentID).Scan(&commentUserID)
		if commentUserID != userID {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		db.Exec("DELETE FROM comments WHERE id = ?", commentID)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}
}

func handleMyTasks(w http.ResponseWriter, r *http.Request) {
	userID := getSessionUser(r)

	rows, _ := db.Query(`
		SELECT t.id, t.project_id, t.title, t.description, t.priority, t.due_date,
		       t.assignee_id, COALESCE(a.username, ''), t.reporter_id, r.username,
		       t.parent_id, t.workflow_id, w.name, w.color, t.created_at
		FROM tasks t
		LEFT JOIN users a ON t.assignee_id = a.id
		JOIN users r ON t.reporter_id = r.id
		JOIN workflows w ON t.workflow_id = w.id
		WHERE t.assignee_id = ?
		AND w.order_index != (SELECT COALESCE(MAX(order_index), 999) FROM workflows WHERE project_id = t.project_id)
		ORDER BY CASE WHEN t.due_date IS NULL THEN 1 ELSE 0 END, t.due_date ASC, t.priority DESC
	`, userID)
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var t Task
		var dueDate sql.NullString
		var assigneeID sql.NullInt64
		rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Priority, &dueDate,
			&assigneeID, &t.Assignee, &t.ReporterID, &t.Reporter, &t.ParentID,
			&t.WorkflowID, &t.Workflow, &t.Color, &t.CreatedAt)
		if dueDate.Valid {
			t.DueDate = dueDate.String
		}
		if assigneeID.Valid {
			t.AssigneeID = assigneeID.Int64
		}
		tasks = append(tasks, t)
	}
	json.NewEncoder(w).Encode(tasks)
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year, month, _ := now.Date()
	startOfMonth := fmt.Sprintf("%d-%02d-01 00:00:00", year, month)
	endOfMonth := fmt.Sprintf("%d-%02d-01 00:00:00", year, month+1)

	rows, _ := db.Query(`
		SELECT u.id, u.username, COUNT(t.id) as task_count
		FROM users u
		LEFT JOIN tasks t ON u.id = t.assignee_id
		WHERE t.id IN (
			SELECT id FROM tasks WHERE updated_at >= ? AND updated_at < ?
			AND workflow_id = (
				SELECT w.id FROM workflows w
				JOIN tasks t2 ON w.project_id = t2.project_id
				WHERE t2.id = tasks.id
				ORDER BY w.order_index DESC LIMIT 1
			)
		) OR t.id IS NULL
		GROUP BY u.id, u.username
		ORDER BY task_count DESC
	`, startOfMonth, endOfMonth)
	defer rows.Close()

	var stats []UserStat
	for rows.Next() {
		var s UserStat
		rows.Scan(&s.UserID, &s.Username, &s.TaskCount)
		stats = append(stats, s)
	}

	json.NewEncoder(w).Encode(stats)
}

func isProjectMember(projectID, userID int64) bool {
	var count int
	db.QueryRow("SELECT COUNT(*) FROM project_members WHERE project_id = ? AND user_id = ?",
		projectID, userID).Scan(&count)
	return count > 0
}

func init() {
	http.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/static/")
		f, err := http.Dir("static").Open(path)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		defer f.Close()
		stat, _ := f.Stat()
		if strings.HasSuffix(path, ".css") {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		} else if strings.HasSuffix(path, ".js") {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		io.Copy(w, f)
		_ = stat
	})
}
