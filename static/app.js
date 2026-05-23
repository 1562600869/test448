let projects = [];
let tasks = [];
let workflows = [];
let users = [];
let currentView = 'projects';

document.addEventListener('DOMContentLoaded', function() {
    initNavigation();
    loadProjects();
    loadUsers();
});

function initNavigation() {
    document.querySelectorAll('.nav-item').forEach(item => {
        item.addEventListener('click', function(e) {
            e.preventDefault();
            const view = this.dataset.view;
            switchView(view);
        });
    });
}

function switchView(view) {
    currentView = view;
    document.querySelectorAll('.nav-item').forEach(item => {
        item.classList.toggle('active', item.dataset.view === view);
    });
    document.querySelectorAll('.view').forEach(v => {
        v.classList.toggle('active', v.id === 'view-' + view);
    });

    if (view === 'projects') loadProjects();
    if (view === 'tasks') initTaskView();
    if (view === 'myTasks') loadMyTasks();
    if (view === 'stats') loadStats();
}

async function api(url, method = 'GET', body = null) {
    const options = { method, headers: {} };
    if (body) {
        options.headers['Content-Type'] = 'application/json';
        options.body = JSON.stringify(body);
    }
    const res = await fetch(url, options);
    if (res.status === 401) {
        window.location.href = '/login';
        return null;
    }
    return await res.json();
}

async function loadProjects() {
    projects = await api('/api/projects');
    renderProjects();
}

function renderProjects() {
    const container = document.getElementById('projectsList');
    if (projects.length === 0) {
        container.innerHTML = '<div class="empty-state"><p>暂无项目，点击右上角创建第一个项目</p></div>';
        return;
    }
    container.innerHTML = projects.map(p => `
        <div class="project-card" onclick="openProjectDetail(${p.id})">
            <div class="project-card-header">
                <h3>${escapeHtml(p.name)}</h3>
                <span class="project-owner">由 ${escapeHtml(p.owner_name)} 创建</span>
            </div>
            <p class="project-desc">${escapeHtml(p.description || '暂无描述')}</p>
            <div class="project-meta">
                <span>📅 ${formatDate(p.created_at)}</span>
            </div>
        </div>
    `).join('');
}

function showCreateProjectModal() {
    document.getElementById('projectModalTitle').textContent = '新建项目';
    document.getElementById('projectName').value = '';
    document.getElementById('projectDesc').value = '';
    document.getElementById('editingProjectID').value = '0';
    openModal('projectModal');
}

async function saveProject() {
    const name = document.getElementById('projectName').value.trim();
    const description = document.getElementById('projectDesc').value.trim();
    if (!name) return;

    const editingID = parseInt(document.getElementById('editingProjectID').value);
    if (editingID > 0) {
        await api('/api/projects/' + editingID, 'PUT', { name, description });
    } else {
        await api('/api/projects', 'POST', { name, description });
    }
    closeModal('projectModal');
    loadProjects();
}

async function openProjectDetail(projectID) {
    const project = projects.find(p => p.id === projectID);
    if (!project) return;

    document.getElementById('detailProjectName').textContent = project.name;
    document.getElementById('detailProjectDesc').textContent = project.description || '暂无描述';
    document.getElementById('detailProjectOwner').textContent = project.owner_name;
    document.getElementById('editingProjectID').value = projectID;

    const currentUserID = parseInt(document.getElementById('currentUserID').value);
    document.getElementById('deleteProjectBtn').style.display =
        project.owner_id === currentUserID ? 'block' : 'none';

    const members = await api('/api/projects/members/' + projectID);
    renderMembers(members, project.owner_id);

    openModal('projectDetailModal');
}

function renderMembers(members, ownerID) {
    const currentUserID = parseInt(document.getElementById('currentUserID').value);
    const container = document.getElementById('membersList');
    container.innerHTML = members.map(m => `
        <div class="member-item">
            <span class="member-name">${escapeHtml(m.username)} ${m.user_id === ownerID ? '(创建者)' : ''}</span>
            ${ownerID === currentUserID && m.user_id !== ownerID ?
                `<button class="btn btn-small btn-danger" onclick="removeMember(${m.user_id})">移除</button>` : ''}
        </div>
    `).join('');
}

async function inviteMember() {
    const username = document.getElementById('inviteUsername').value.trim();
    const projectID = parseInt(document.getElementById('editingProjectID').value);
    if (!username) return;

    const res = await api('/api/projects/members/' + projectID, 'POST', { username });
    if (res.error) {
        alert(res.error);
        return;
    }
    document.getElementById('inviteUsername').value = '';
    const members = await api('/api/projects/members/' + projectID);
    const project = projects.find(p => p.id === projectID);
    renderMembers(members, project.owner_id);
}

async function removeMember(userID) {
    if (!confirm('确定要移除该成员吗？')) return;
    const projectID = parseInt(document.getElementById('editingProjectID').value);
    await api('/api/projects/members/' + projectID + '/' + userID, 'DELETE');
    const members = await api('/api/projects/members/' + projectID);
    const project = projects.find(p => p.id === projectID);
    renderMembers(members, project.owner_id);
}

async function deleteProject() {
    if (!confirm('确定要删除该项目吗？所有任务和数据将被永久删除。')) return;
    const projectID = parseInt(document.getElementById('editingProjectID').value);
    await api('/api/projects/' + projectID, 'DELETE');
    closeModal('projectDetailModal');
    loadProjects();
}

async function loadUsers() {
    users = await api('/api/users');
}

async function initTaskView() {
    await loadProjects();
    const select = document.getElementById('taskProjectSelect');
    select.innerHTML = projects.map(p => `<option value="${p.id}">${escapeHtml(p.name)}</option>`).join('');
    if (projects.length > 0) {
        const pid = parseInt(document.getElementById('currentProjectID').value) || projects[0].id;
        select.value = pid;
        document.getElementById('currentProjectID').value = pid;
        await loadTasks();
    } else {
        document.getElementById('kanbanBoard').innerHTML =
            '<div class="empty-state"><p>请先创建一个项目</p></div>';
    }
}

async function loadTasks() {
    const projectID = parseInt(document.getElementById('taskProjectSelect').value);
    document.getElementById('currentProjectID').value = projectID;

    tasks = await api('/api/tasks?project_id=' + projectID);
    workflows = await api('/api/workflows/' + projectID);

    const assigneeSelect = document.getElementById('taskAssignee');
    assigneeSelect.innerHTML = '<option value="0">未分配</option>' +
        users.map(u => `<option value="${u.id}">${escapeHtml(u.username)}</option>`).join('');

    const workflowSelect = document.getElementById('taskWorkflow');
    workflowSelect.innerHTML = workflows.map(w =>
        `<option value="${w.id}">${escapeHtml(w.name)}</option>`).join('');

    const parentSelect = document.getElementById('taskParent');
    parentSelect.innerHTML = '<option value="0">无</option>' +
        tasks.filter(t => t.parent_id === 0).map(t =>
            `<option value="${t.id}">${escapeHtml(t.title)}</option>`).join('');

    renderKanban();
}

function renderKanban() {
    const board = document.getElementById('kanbanBoard');
    if (workflows.length === 0) {
        board.innerHTML = '<div class="empty-state"><p>暂无工作流状态</p></div>';
        return;
    }

    board.innerHTML = workflows.map(wf => {
        const columnTasks = tasks.filter(t => t.workflow_id === wf.id);
        return `
            <div class="kanban-column">
                <div class="kanban-column-header" style="border-left-color: ${wf.color}">
                    <h4>${escapeHtml(wf.name)}</h4>
                    <span class="task-count">${columnTasks.length}</span>
                </div>
                <div class="kanban-tasks">
                    ${columnTasks.map(t => renderTaskCard(t)).join('')}
                    ${columnTasks.length === 0 ? '<div class="empty-column">暂无任务</div>' : ''}
                </div>
            </div>
        `;
    }).join('');
}

function renderTaskCard(task) {
    const priorityColors = { 1: '#10b981', 2: '#f59e0b', 3: '#ef4444' };
    const priorityLabels = { 1: '低', 2: '中', 3: '高' };
    const subtasksCount = (task.subtasks || []).length;
    const completedSubtasks = (task.subtasks || []).filter(st => {
        const maxOrder = Math.max(...workflows.map(w => w.order_index));
        return workflows.find(w => w.id === st.workflow_id)?.order_index === maxOrder;
    }).length;

    return `
        <div class="task-card" onclick="openTaskDetail(${task.id})">
            <div class="task-card-header">
                <h5>${escapeHtml(task.title)}</h5>
                <span class="priority-dot" style="background: ${priorityColors[task.priority]}"
                      title="优先级: ${priorityLabels[task.priority]}"></span>
            </div>
            <p class="task-desc">${escapeHtml((task.description || '').substring(0, 80))}${task.description && task.description.length > 80 ? '...' : ''}</p>
            <div class="task-meta">
                ${task.assignee ? `<span class="task-assignee">👤 ${escapeHtml(task.assignee)}</span>` : ''}
                ${task.due_date ? `<span class="task-due ${isOverdue(task.due_date) ? 'overdue' : ''}">📅 ${task.due_date}</span>` : ''}
            </div>
            ${subtasksCount > 0 ? `
                <div class="task-subtasks">
                    <div class="subtask-progress">
                        <div class="subtask-progress-bar" style="width: ${(completedSubtasks / subtasksCount * 100)}%"></div>
                    </div>
                    <span>${completedSubtasks}/${subtasksCount} 子任务</span>
                </div>
            ` : ''}
        </div>
    `;
}

function isOverdue(dateStr) {
    if (!dateStr) return false;
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    return new Date(dateStr) < today;
}

function showCreateTaskModal() {
    const currentProjectID = parseInt(document.getElementById('currentProjectID').value);
    if (currentProjectID === 0) {
        alert('请先选择或创建一个项目');
        return;
    }
    document.getElementById('taskModalTitle').textContent = '新建任务';
    document.getElementById('taskTitle').value = '';
    document.getElementById('taskDesc').value = '';
    document.getElementById('taskPriority').value = '2';
    document.getElementById('taskDueDate').value = '';
    document.getElementById('taskAssignee').value = '0';
    document.getElementById('taskWorkflow').value = workflows[0]?.id || '';
    document.getElementById('taskParent').value = '0';
    document.getElementById('editingTaskID').value = '0';
    openModal('taskModal');
}

async function saveTask() {
    const title = document.getElementById('taskTitle').value.trim();
    if (!title) return;

    const data = {
        project_id: parseInt(document.getElementById('currentProjectID').value),
        title,
        description: document.getElementById('taskDesc').value.trim(),
        priority: parseInt(document.getElementById('taskPriority').value),
        due_date: document.getElementById('taskDueDate').value || null,
        assignee_id: parseInt(document.getElementById('taskAssignee').value) || null,
        parent_id: parseInt(document.getElementById('taskParent').value) || 0,
        workflow_id: parseInt(document.getElementById('taskWorkflow').value)
    };

    const editingID = parseInt(document.getElementById('editingTaskID').value);
    if (editingID > 0) {
        delete data.project_id;
        delete data.parent_id;
        await api('/api/tasks/' + editingID, 'PUT', data);
    } else {
        await api('/api/tasks', 'POST', data);
    }
    closeModal('taskModal');
    loadTasks();
}

async function openTaskDetail(taskID) {
    event.stopPropagation();
    const task = await api('/api/tasks/' + taskID);
    if (!task) return;

    document.getElementById('currentTaskID').value = task.id;
    document.getElementById('currentTaskWorkflowID').value = task.workflow_id;
    document.getElementById('detailTaskTitle').textContent = task.title;
    document.getElementById('detailTaskDesc').textContent = task.description || '暂无描述';
    document.getElementById('detailTaskReporter').textContent = task.reporter;
    document.getElementById('detailTaskAssignee').textContent = task.assignee || '未分配';
    document.getElementById('detailTaskDueDate').textContent = task.due_date || '未设置';

    const priorityLabels = { 1: '低优先级', 2: '中优先级', 3: '高优先级' };
    const priorityColors = { 1: '#10b981', 2: '#f59e0b', 3: '#ef4444' };
    document.getElementById('detailTaskPriority').textContent = priorityLabels[task.priority];
    document.getElementById('detailTaskPriority').style.background = priorityColors[task.priority];
    document.getElementById('detailTaskStatus').textContent = task.workflow;
    document.getElementById('detailTaskStatus').style.background = task.color;

    const currentWf = workflows.find(w => w.id === task.workflow_id);
    const currentIndex = workflows.findIndex(w => w.id === task.workflow_id);
    document.getElementById('prevStatusBtn').style.display = currentIndex > 0 ? 'inline-block' : 'none';
    document.getElementById('nextStatusBtn').style.display =
        currentIndex < workflows.length - 1 ? 'inline-block' : 'none';

    renderComments(task.comments || []);

    openModal('taskDetailModal');
}

function renderComments(comments) {
    const container = document.getElementById('commentsList');
    if (comments.length === 0) {
        container.innerHTML = '<p class="muted">暂无评论</p>';
        return;
    }
    container.innerHTML = comments.map(c => `
        <div class="comment-item">
            <div class="comment-header">
                <strong>${escapeHtml(c.username)}</strong>
                <span class="comment-time">${formatDateTime(c.created_at)}</span>
            </div>
            <p class="comment-content">${escapeHtml(c.content)}</p>
            ${c.attachment_url ? `
                <a href="${c.attachment_url}" target="_blank" class="attachment-link">
                    📎 查看附件
                </a>
            ` : ''}
        </div>
    `).join('');
}

async function addComment() {
    const content = document.getElementById('commentContent').value.trim();
    if (!content) return;

    const taskID = parseInt(document.getElementById('currentTaskID').value);
    const attachmentURL = document.getElementById('commentAttachment').value.trim();

    await api('/api/comments/' + taskID, 'POST', {
        content,
        attachment_url: attachmentURL || null
    });

    document.getElementById('commentContent').value = '';
    document.getElementById('commentAttachment').value = '';

    const task = await api('/api/tasks/' + taskID);
    renderComments(task.comments || []);
}

async function changeTaskStatus(direction) {
    const taskID = parseInt(document.getElementById('currentTaskID').value);
    const currentWfID = parseInt(document.getElementById('currentTaskWorkflowID').value);
    const currentIndex = workflows.findIndex(w => w.id === currentWfID);
    const newIndex = currentIndex + direction;

    if (newIndex < 0 || newIndex >= workflows.length) return;

    const newWf = workflows[newIndex];
    const task = tasks.find(t => t.id === taskID) || await api('/api/tasks/' + taskID);

    await api('/api/tasks/' + taskID, 'PUT', {
        title: task.title,
        description: task.description,
        priority: task.priority,
        due_date: task.due_date || null,
        assignee_id: task.assignee_id || null,
        workflow_id: newWf.id
    });

    document.getElementById('currentTaskWorkflowID').value = newWf.id;
    document.getElementById('detailTaskStatus').textContent = newWf.name;
    document.getElementById('detailTaskStatus').style.background = newWf.color;

    document.getElementById('prevStatusBtn').style.display = newIndex > 0 ? 'inline-block' : 'none';
    document.getElementById('nextStatusBtn').style.display =
        newIndex < workflows.length - 1 ? 'inline-block' : 'none';

    loadTasks();
}

async function deleteTask() {
    if (!confirm('确定要删除该任务吗？')) return;
    const taskID = parseInt(document.getElementById('currentTaskID').value);
    await api('/api/tasks/' + taskID, 'DELETE');
    closeModal('taskDetailModal');
    loadTasks();
}

async function showWorkflowModal() {
    const projectID = parseInt(document.getElementById('currentProjectID').value);
    if (projectID === 0) {
        alert('请先选择一个项目');
        return;
    }
    workflows = await api('/api/workflows/' + projectID);
    renderWorkflows();
    openModal('workflowModal');
}

function renderWorkflows() {
    const container = document.getElementById('workflowList');
    container.innerHTML = workflows.map(wf => `
        <div class="workflow-item" draggable="true" data-id="${wf.id}">
            <div class="workflow-color" style="background: ${wf.color}"></div>
            <input type="text" class="workflow-name-input" value="${escapeHtml(wf.name)}"
                   onchange="updateWorkflow(${wf.id}, this.value, '${wf.color}', ${wf.order_index})">
            <input type="color" value="${wf.color}"
                   onchange="updateWorkflow(${wf.id}, '${escapeHtml(wf.name)}', this.value, ${wf.order_index})">
            <button class="btn btn-small btn-danger" onclick="deleteWorkflow(${wf.id})">删除</button>
        </div>
    `).join('');
}

async function addWorkflow() {
    const projectID = parseInt(document.getElementById('currentProjectID').value);
    const name = document.getElementById('newWorkflowName').value.trim();
    const color = document.getElementById('newWorkflowColor').value;
    if (!name) return;

    await api('/api/workflows/' + projectID, 'POST', { name, color });
    document.getElementById('newWorkflowName').value = '';
    workflows = await api('/api/workflows/' + projectID);
    renderWorkflows();
}

async function updateWorkflow(id, name, color, orderIndex) {
    const projectID = parseInt(document.getElementById('currentProjectID').value);
    await api('/api/workflows/' + projectID + '/' + id, 'PUT', { name, color, order_index: orderIndex });
    loadTasks();
}

async function deleteWorkflow(id) {
    if (!confirm('确定要删除该状态吗？只有没有任务使用时才能删除。')) return;
    const projectID = parseInt(document.getElementById('currentProjectID').value);
    const res = await api('/api/workflows/' + projectID + '/' + id, 'DELETE');
    if (res.error) {
        alert(res.error);
        return;
    }
    workflows = await api('/api/workflows/' + projectID);
    renderWorkflows();
    loadTasks();
}

async function loadMyTasks() {
    const myTasks = await api('/api/my-tasks');
    const container = document.getElementById('myTasksList');

    if (myTasks.length === 0) {
        container.innerHTML = '<div class="empty-state"><p>暂无分配给你的任务</p></div>';
        return;
    }

    container.innerHTML = `
        <table class="data-table">
            <thead>
                <tr>
                    <th>任务标题</th>
                    <th>优先级</th>
                    <th>状态</th>
                    <th>截止日期</th>
                    <th>报告人</th>
                    <th>操作</th>
                </tr>
            </thead>
            <tbody>
                ${myTasks.map(t => {
                    const priorityLabels = { 1: '低', 2: '中', 3: '高' };
                    const priorityColors = { 1: '#10b981', 2: '#f59e0b', 3: '#ef4444' };
                    return `
                        <tr>
                            <td>${escapeHtml(t.title)}</td>
                            <td><span class="priority-badge" style="background: ${priorityColors[t.priority]}">${priorityLabels[t.priority]}</span></td>
                            <td><span class="status-badge" style="background: ${t.color}">${escapeHtml(t.workflow)}</span></td>
                            <td class="${isOverdue(t.due_date) ? 'overdue' : ''}">${t.due_date || '-'}</td>
                            <td>${escapeHtml(t.reporter)}</td>
                            <td><button class="btn btn-small" onclick="openTaskDetail(${t.id})">查看</button></td>
                        </tr>
                    `;
                }).join('')}
            </tbody>
        </table>
    `;
}

async function loadStats() {
    const stats = await api('/api/stats');
    drawChart(stats);
    renderStatsTable(stats);
}

function drawChart(stats) {
    const canvas = document.getElementById('statsChart');
    const ctx = canvas.getContext('2d');

    const dpr = window.devicePixelRatio || 1;
    const rect = canvas.getBoundingClientRect();
    canvas.width = rect.width * dpr;
    canvas.height = rect.height * dpr;
    ctx.scale(dpr, dpr);

    const width = rect.width;
    const height = rect.height;
    const padding = { top: 30, right: 30, bottom: 60, left: 60 };
    const chartWidth = width - padding.left - padding.right;
    const chartHeight = height - padding.top - padding.bottom;

    ctx.clearRect(0, 0, width, height);

    if (stats.length === 0) {
        ctx.fillStyle = '#6b7280';
        ctx.font = '14px sans-serif';
        ctx.textAlign = 'center';
        ctx.fillText('暂无统计数据', width / 2, height / 2);
        return;
    }

    const maxValue = Math.max(...stats.map(s => s.task_count), 1);
    const barWidth = Math.min(60, (chartWidth / stats.length) * 0.7);
    const barGap = (chartWidth - barWidth * stats.length) / (stats.length + 1);

    const colors = ['#3b82f6', '#10b981', '#f59e0b', '#ef4444', '#8b5cf6', '#ec4899', '#06b6d4', '#84cc16'];

    ctx.strokeStyle = '#e5e7eb';
    ctx.lineWidth = 1;
    for (let i = 0; i <= 5; i++) {
        const y = padding.top + (chartHeight / 5) * i;
        ctx.beginPath();
        ctx.moveTo(padding.left, y);
        ctx.lineTo(width - padding.right, y);
        ctx.stroke();

        const value = Math.round(maxValue - (maxValue / 5) * i);
        ctx.fillStyle = '#6b7280';
        ctx.font = '12px sans-serif';
        ctx.textAlign = 'right';
        ctx.fillText(value.toString(), padding.left - 10, y + 4);
    }

    stats.forEach((stat, i) => {
        const x = padding.left + barGap + i * (barWidth + barGap);
        const barHeight = (stat.task_count / maxValue) * chartHeight;
        const y = padding.top + chartHeight - barHeight;

        const gradient = ctx.createLinearGradient(x, y, x, y + barHeight);
        gradient.addColorStop(0, colors[i % colors.length]);
        gradient.addColorStop(1, colors[i % colors.length] + '88');

        ctx.fillStyle = gradient;
        ctx.beginPath();
        ctx.roundRect(x, y, barWidth, barHeight, 4);
        ctx.fill();

        ctx.fillStyle = '#1f2937';
        ctx.font = 'bold 14px sans-serif';
        ctx.textAlign = 'center';
        ctx.fillText(stat.task_count.toString(), x + barWidth / 2, y - 8);

        ctx.fillStyle = '#4b5563';
        ctx.font = '12px sans-serif';
        ctx.save();
        ctx.translate(x + barWidth / 2, height - padding.bottom + 20);
        ctx.rotate(-0.5);
        ctx.fillText(stat.username, 0, 0);
        ctx.restore();
    });

    ctx.fillStyle = '#1f2937';
    ctx.font = 'bold 14px sans-serif';
    ctx.textAlign = 'center';
    ctx.fillText('本月完成任务数', width / 2, 20);
}

function renderStatsTable(stats) {
    const container = document.getElementById('statsTable');
    const total = stats.reduce((sum, s) => sum + s.task_count, 0);

    container.innerHTML = `
        <table class="data-table">
            <thead>
                <tr>
                    <th>排名</th>
                    <th>用户</th>
                    <th>完成任务数</th>
                    <th>占比</th>
                </tr>
            </thead>
            <tbody>
                ${stats.map((s, i) => `
                    <tr>
                        <td>${i + 1}</td>
                        <td>${escapeHtml(s.username)}</td>
                        <td><strong>${s.task_count}</strong></td>
                        <td>${total > 0 ? (s.task_count / total * 100).toFixed(1) : 0}%</td>
                    </tr>
                `).join('')}
                <tr class="total-row">
                    <td colspan="2"><strong>合计</strong></td>
                    <td><strong>${total}</strong></td>
                    <td>100%</td>
                </tr>
            </tbody>
        </table>
    `;
}

function openModal(id) {
    document.getElementById(id).style.display = 'block';
}

function closeModal(id) {
    document.getElementById(id).style.display = 'none';
}

window.addEventListener('click', function(e) {
    if (e.target.classList.contains('modal')) {
        e.target.style.display = 'none';
    }
});

function escapeHtml(str) {
    if (!str) return '';
    const div = document.createElement('div');
    div.textContent = str;
    return div.innerHTML;
}

function formatDate(dateStr) {
    if (!dateStr) return '';
    return new Date(dateStr).toLocaleDateString('zh-CN');
}

function formatDateTime(dateStr) {
    if (!dateStr) return '';
    return new Date(dateStr).toLocaleString('zh-CN');
}

if (!CanvasRenderingContext2D.prototype.roundRect) {
    CanvasRenderingContext2D.prototype.roundRect = function(x, y, w, h, r) {
        if (w < 2 * r) r = w / 2;
        if (h < 2 * r) r = h / 2;
        this.beginPath();
        this.moveTo(x + r, y);
        this.arcTo(x + w, y, x + w, y + h, r);
        this.arcTo(x + w, y + h, x, y + h, r);
        this.arcTo(x, y + h, x, y, r);
        this.arcTo(x, y, x + w, y, r);
        this.closePath();
        return this;
    };
}
