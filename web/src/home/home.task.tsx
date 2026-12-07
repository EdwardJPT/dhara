import { useEffect, useState } from "preact/hooks";

import type { Project, Task } from "./types";
import type { HomeTaskActions } from "./task-actions";
import { formattingDateObj, todayUserTimeZone } from "../utils";

export const taskTitleClass = "text-[0.9375rem]/6 font-medium text-[#27354a] wrap-anywhere sm:text-[1.0625rem]/7";
export const taskDescriptionClass = "text-[0.8125rem]/5 text-gray-600 wrap-anywhere sm:text-[0.9375rem]/6";

interface TaskStatusCheckboxProps {
  task: Task;
  actions: HomeTaskActions;
  setErrorMessage: (message: string) => void;
  class: string;
  id?: string;
}

export function TaskStatusCheckbox({ task, actions, setErrorMessage, id, class: className }: TaskStatusCheckboxProps) {
  return (
    <input
      type="checkbox"
      id={id}
      class={className}
      checked={task.is_done}
      aria-label={`Mark task "${task.task_title}" as ${task.is_done ? "incomplete" : "complete"}`}
      aria-disabled={actions.pendingTasks.value.has(task.task_id)}
      onClick={event => event.stopPropagation()}
      onChange={async (event) => {
        const input = event.currentTarget;
        const checked = input.checked;
        input.checked = task.is_done;
        try {
          await actions.setTaskStatus(task.task_id, checked);
        } catch (error) {
          setErrorMessage(error instanceof Error ? error.message : "Could not update the task.");
        }
      }}
    />
  );
}

interface TaskDetailsProps {
  task: Task;
  project: Project | undefined;
  actions: HomeTaskActions;
  onClose: () => void;
}

const today = todayUserTimeZone();

export function TaskDetails({ task, project, actions, onClose }: TaskDetailsProps) {
  const [error, setError] = useState("");
  const [formData, setFormData] = useState({
    task_title: task.task_title,
    task_desc: task.task_desc,
    task_priority: task.priority,
    task_due_date: task.due_date,
    task_is_done: task.is_done,
    task_done_date: task.done_date,
  });

  const handleChange = (e: Event) => {
    const target = e.target as HTMLInputElement | HTMLTextAreaElement;
    const { name, value, type } = target;
    setFormData((prev) => {
      // First, update the field that triggered the change
      const newData = {
        ...prev,
        [name]: type === "checkbox" ? (target as HTMLInputElement).checked
          : type === "number" ? parseInt(value) || 0 : value,
      };
      // Then handle specific logic for dates based on the name
      if (name === "task_is_done") {
        // If checked is true, set to current unix time. If false, reset to 0
        newData.task_done_date = (target as HTMLInputElement).checked
          ? Math.floor(Date.now() / 1000) : 0;
      }

      if (name === "task_done_date") {
        newData.task_done_date = Math.floor(new Date(value).getTime() / 1000);
      }

      return newData;
    });
  };

  const submitEditTask = async (e: Event) => {
    e.preventDefault();

    setError("");
    try {
      const saved = await actions.saveTask(task.task_id, {
        task_title: formData.task_title,
        task_desc: formData.task_desc,
        priority: formData.task_priority,
        due_date: formData.task_due_date,
        is_done: formData.task_is_done,
        done_date: formData.task_done_date,
      });
      if (saved) onClose();
    } catch (error) {
      setError(error instanceof Error ? error.message : "Could not save the task.");
    }
  };

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      onClose();
    };

    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [onClose]);

  return (
    <form
      onSubmit={submitEditTask}
      class="fixed top-1/2 left-1/2 z-13 flex h-[90dvh] max-h-[90dvh] w-9/10 -translate-1/2 flex-col overflow-hidden rounded-xl border border-background bg-white shadow-lg md:h-auto md:max-w-2xl"
    >
      <div class="flex shrink-0 items-center justify-start bg-linear-to-r from-hover to-background p-4 pr-16 sm:p-5 sm:pr-16">
        <h2 class="text-xl sm:text-2xl font-bold text-white">Task Details</h2>
      </div>

      <span
        class="absolute top-2 right-2 flex h-11 w-11 items-center justify-center cursor-pointer text-2xl font-extrabold text-white sm:top-5 sm:right-5 sm:h-auto sm:w-auto"
        onClick={onClose}
      >
        &#x2715;
      </span>

      <div class="min-h-0 min-w-0 flex-1 overflow-y-auto p-4 sm:p-6">
        {/* Project Info (Read-only) */}
        <div class="mb-6 rounded-lg bg-gray-100 p-4">
          <h3 class="mb-1 text-lg font-semibold text-gray-800">Project</h3>
          <div className="flex flex-row flex-wrap items-center gap-y-1">
            <h2 class="min-w-0 text-xl font-bold text-background wrap-anywhere">
              {project?.project_title}
            </h2>
            {project?.priority && (
              <span class="ml-1 inline-block rounded bg-blue-100 px-2 py-1 text-xs font-medium text-background">
                Priority Project
              </span>
            )}
          </div>
        </div>

        <div class="grid grid-cols-1 gap-2">
          {/* Task Title */}
          <div class="mb-4">
            <label
              class="mb-2 block text-sm font-bold text-gray-700"
              for="task_title"
            >
              Task Title
            </label>
            <input
              type="text"
              id="task_title"
              name="task_title"
              value={formData.task_title}
              onChange={handleChange}
              required
              class="min-h-11 min-w-0 w-full rounded-md border border-gray-300 px-3 py-2 text-base focus:ring-2 focus:ring-blue-500 focus:outline-none sm:min-h-0"
            />
          </div>

          {/* Task Description */}
          <div class="mb-4">
            <label
              class="mb-2 block text-sm font-bold text-gray-700"
              for="task_desc"
            >
              Task Description
            </label>
            <textarea
              name="task_desc"
              value={formData.task_desc}
              onChange={handleChange}
              className="w-full rounded-lg border border-gray-300 px-3 py-2 text-base outline-none focus:border-transparent focus:ring-1 focus:ring-blue-500"
              rows={4}
            />
          </div>

          {/* Priority Toggle */}
          <div class="mb-4 flex items-center justify-between rounded-md bg-gray-100 p-3">
            <label for="priority-toggle" class="text-base font-medium text-gray-700 cursor-pointer">
              Priority
            </label>
            <div class="flex items-center">
              <span class="mr-2 text-sm text-gray-500">No</span>
              <button
                id="priority-toggle"
                onClick={() =>
                  setFormData((prev) => ({
                    ...prev,
                    task_priority: !prev.task_priority,
                  }))
                }
                type="button"
                class={`
                  relative inline-flex h-6 w-11 items-center rounded-full transition cursor-pointer before:absolute before:-inset-y-2.5 before:inset-x-0 sm:before:hidden
                  ${formData.task_priority ? "bg-background" : "bg-gray-400"}
                `}
              >
                <span
                  class={`inline-block h-4 w-4 transform rounded-full bg-white transition ease-in-out
                    ${formData.task_priority ? "translate-x-6" : "translate-x-1"}`}
                ></span>
              </button>
              <span class="ml-2 text-sm text-gray-500">Yes</span>
            </div>
          </div>

          {/* Due Date */}
          <div class="mb-4">
            <label
              class="mb-2 block text-sm font-bold text-gray-700"
              for="task_due_date"
            >
              Due Date
            </label>
            <input
              type="date"
              id="task_due_date"
              name="task_due_date"
              value={formData.task_due_date}
              onChange={handleChange}
              class="min-h-11 min-w-0 w-full rounded-md border border-gray-300 px-3 py-2 text-base focus:ring-2 focus:ring-blue-500 focus:outline-none sm:min-h-0"
              min={today}
            />
          </div>

          {/* Completion */}
          <div class="mb-4">
            <label class="flex min-h-11 items-center sm:min-h-0">
              <input
                id="task-complete-button"
                type="checkbox"
                name="task_is_done"
                checked={formData.task_is_done}
                onChange={handleChange}
                class="h-4 w-4 shrink-0 rounded text-blue-600 focus:ring-blue-500"
              />
              {formData.task_is_done
                ? <label for="task-complete-button" class="ml-2 text-gray-800 cursor-pointer">The task is complete.</label>
                : <span class="ml-2 text-gray-700">Mark this task as complete?</span>
              }
            </label>
            {formData.task_is_done && (
              <div class="mt-2">
                <label
                  class="mb-2 block text-sm font-bold text-gray-700"
                  for="task_done_date"
                >
                  Completion Date
                </label>
                <input
                  type="date"
                  id="task_done_date"
                  name="task_done_date"
                  value={formattingDateObj(new Date(formData.task_done_date * 1000))}
                  onChange={handleChange}
                  class="min-h-11 min-w-0 w-full rounded-md border border-gray-300 px-3 py-2 text-base focus:ring-2 focus:ring-blue-500 focus:outline-none sm:min-h-0"
                />
              </div>
            )}
          </div>
        </div>

        {error && <p class="mt-4 text-sm text-red-700" role="alert">{error}</p>}

        {/* Action Buttons */}
        <div class="mt-6 flex shrink-0 justify-end space-x-3 pb-2">
          <button
            type="submit"
            disabled={actions.pendingTasks.value.has(task.task_id)}
            class="min-h-11 w-full rounded-md bg-blue-600 px-4 py-2 text-white cursor-pointer hover:bg-blue-700 focus:ring-2 focus:ring-blue-500 focus:ring-offset-2 focus:outline-none sm:min-h-0 sm:w-auto"
          >
            Save Changes
          </button>
        </div>
      </div>
    </form>
  );
}
