import { batch, Signal, useSignal } from "@preact/signals";
import type { Task } from "./types";

export type TaskEdits = Pick<Task,
    "task_title" | "task_desc" | "priority" | "due_date" | "is_done" | "done_date">;

export function useHomeTaskActions(
    tasks: Signal<Task[]>,
    setProjects: (projectId: number, checked: boolean) => void,
    isDemo: boolean,
) {
    const pendingTasks = useSignal(new Set<number>());

    async function updateTask(
        current: Task,
        changes: Partial<TaskEdits>,
        url: string,
        method: "PATCH" | "PUT",
        body: object,
    ) {
        const taskId = current.task_id;
        if (pendingTasks.value.has(taskId)) return false;
        pendingTasks.value = new Set([...pendingTasks.value, taskId]);

        try {
            if (!isDemo) {
                const response = await fetch(url, {
                    method,
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(body),
                });
                if (response.redirected) {
                    window.location.replace(response.url);
                    return false;
                }
                const data = await response.json();
                if (!response.ok || !data.success) {
                    throw new Error(data.message || "Could not update the task.");
                }
            }

            batch(() => {
                // The changes in Projects
                const newDoneStatus = changes.is_done;
                const hasCompletionStatus = newDoneStatus !== undefined;
                const completionStatusChanged = newDoneStatus !== current.is_done;
                if (hasCompletionStatus && completionStatusChanged) {
                    setProjects(current.project_id, newDoneStatus);
                }
                // The changes in Tasks
                tasks.value = tasks.value.map(task => task.task_id === taskId
                    ? { ...task, ...changes }
                    : task
                );
            });
            return true;
        } finally {
            const remaining = new Set(pendingTasks.value);
            remaining.delete(taskId);
            pendingTasks.value = remaining;
        }
    }

    async function setTaskStatus(taskId: number, checked: boolean) {
        const task = tasks.value.find(task => task.task_id === taskId);
        if (!task || task.is_done === checked) return false;
        const changes = {
            is_done: checked,
            done_date: checked ? Math.floor(Date.now() / 1000) : 0,
        };
        return updateTask(task, changes, `/task/${taskId}/status`, "PATCH", {
            doneStatus: checked,
            taskId,
            projectId: task.project_id,
        });
    }

    async function setTaskDueDate(taskId: number, due_date: string) {
        const task = tasks.value.find(task => task.task_id === taskId);
        if (!task) return false;
        return updateTask(task, { due_date }, `/task/${taskId}/due-date`, "PATCH", {
            due_date,
            taskId,
        });
    }

    async function saveTask(taskId: number, edits: TaskEdits) {
        const task = tasks.value.find(task => task.task_id === taskId);
        if (!task) return false;
        return updateTask(task, edits, `/task/${taskId}`, "PUT", {
            task_title: edits.task_title,
            task_desc: edits.task_desc,
            task_priority: edits.priority,
            task_due_date: edits.due_date,
            task_is_done: edits.is_done,
            task_done_date: edits.done_date,
        });
    }

    return { pendingTasks, setTaskStatus, setTaskDueDate, saveTask };
}

export type HomeTaskActions = ReturnType<typeof useHomeTaskActions>;
