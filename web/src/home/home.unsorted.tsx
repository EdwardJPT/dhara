import { Signal, useComputed, useSignal } from "@preact/signals";

import { todayUserTimeZone } from "../utils"
import { Project, Task, UnsortedTask } from "./types";
import { convertToTask } from "./utils";

type UnsortedInput = {
  unsorted_title: string;
  unsorted_desc: string;
  priority: string;
  unsorted_due_date: string;
};

export async function addUnsortedTask(
  unsorteds: Signal<UnsortedTask[]>,
  isDemo: boolean,
  input: UnsortedInput,
) {
  let id = Date.now();
  let userId = 1;
  if (!isDemo) {
    const response = await fetch("/unsorted-task", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    });
    if (response.redirected) {
      window.location.replace(response.url);
      return false;
    }
    const result = await response.json();
    if (!response.ok || !result.success) {
      throw new Error(result.message || "Could not save the unsorted task.");
    }
    id = result.data.unsorted_id;
    userId = result.data.user_id;
  }

  unsorteds.value = [{
    unsorted_id: id,
    user_id: userId,
    unsorted_title: input.unsorted_title,
    unsorted_desc: input.unsorted_desc,
    priority: input.priority === "on",
    is_done: false,
    done_date: 0,
    due_date: input.unsorted_due_date,
    created_at: new Date().toISOString(),
  }, ...unsorteds.value];
  return true;
}

export type CreateUnsortedTask = (input: UnsortedInput) => Promise<boolean>;

interface UnsortedProps {
  unsorteds: Signal<UnsortedTask[]>;
  showUnsorted: Signal<boolean>;
  projects: Signal<Project[]>;
  tasks: Signal<Task[]>;
  createUnsortedTask: CreateUnsortedTask;
  setErrorMessage: (message: string) => string;
  isDemo: boolean;
}

const today = todayUserTimeZone();

interface UnsortedTaskCardProps {
  unsorted: UnsortedTask;
  index: number;
  idsToDelete: Signal<number[]>;
  showDeleteButton: { [key: number]: boolean };
  projects: Signal<Project[]>;
  toggleUnsortedDoneStatus: (checked: boolean, unsorted_id: number) => Promise<void>;
  handleDelete: (unsorted_id: number) => Promise<void>;
  handleAssignProject: (e: Event) => Promise<void>;
}

const UnsortedTaskCard = ({
  unsorted,
  index,
  idsToDelete,
  showDeleteButton,
  projects,
  toggleUnsortedDoneStatus,
  handleDelete,
  handleAssignProject,
}: UnsortedTaskCardProps) => {
  const selectedProject = useSignal("");

  return (
    <div
      class={`${index % 2 === 0 ? 'bg-[#cbfdfa]' : 'bg-white'} flex min-w-0 flex-col items-start p-3 sm:p-4 shadow-sm mb-2 border border-teal-100`}
    >
      <div class="flex min-w-0 w-full flex-col justify-between gap-2 sm:flex-row">
        <div class="grid min-w-0 flex-1 grid-cols-[1.25rem_minmax(0,1fr)] gap-x-2 gap-y-1">
          <input
            type="checkbox"
            checked={unsorted.is_done}
            onClick={(e: Event) => {
              const target = e.target as HTMLInputElement;
              toggleUnsortedDoneStatus(target.checked, unsorted.unsorted_id);
            }}
            class="mt-0.5 h-5 w-5 rounded border-teal-300 text-teal-600 focus:ring-teal-500"
          />
          <h4 class="text-base font-semibold text-slate-700 wrap-anywhere">
            {unsorted.unsorted_title}
          </h4>
          {unsorted.priority &&
            <p class="group relative col-start-1 row-start-2 flex justify-center text-lg/5 font-bold">
              ! <span class="hidden font-normal bg-background text-white absolute text-base py-1 px-2 left-5 group-hover:block">Priority</span>
            </p>
          }
          <p class="col-start-2 row-start-2 text-slate-900 text-sm mb-2 md:mb-0 wrap-anywhere">
            {unsorted.unsorted_desc}
          </p>
        </div>
        <div class="flex shrink-0 flex-col justify-center pl-7 text-left sm:pl-0 sm:text-right text-gray-500 font-semibold text-xs sm:min-w-30">
          <span class="mt-1">
            {unsorted.due_date ? (
              <span>
                Due date: {unsorted.due_date}
              </span>
            ) : (
              <span class="text-slate-800 italic">No due date</span>
            )}
          </span>
          <span>Created at: {unsorted.created_at.slice(0, 10)}</span>
        </div>
      </div>
      <form
        id={`assignUnsortedToProject-${unsorted.unsorted_id}`}
        onSubmit={handleAssignProject}
        class="flex min-w-0 flex-row items-center w-full mt-2 sm:mt-0"
      >
        <div class="w-5 shrink-0 mr-2 relative flex justify-center items-center">
          <img
            onClick={() => {
              const id = unsorted.unsorted_id;
              const isSelected = idsToDelete.value.includes(id);
              idsToDelete.value = isSelected
                ? idsToDelete.value.filter(existingId => existingId !== id)
                : [...idsToDelete.value, id];
            }}
            src="/static/images/bin.svg"
            alt="delete button"
            class="cursor-pointer h-4 w-4 sm:p-0"
          />
          {showDeleteButton[unsorted.unsorted_id] && (
            <span class="absolute z-10 cursor-text bottom-full left-0.5 w-48 whitespace-normal bg-background text-white p-2 flex items-center sm:top-8 sm:bottom-auto sm:w-max sm:whitespace-nowrap">
              Delete this unsorted tasks?
              <span
                class="ml-2 flex min-h-11 min-w-11 shrink-0 items-center justify-center text-xl cursor-pointer hover:bg-hover px-1 sm:min-h-0 sm:min-w-0"
                onClick={() => handleDelete(unsorted.unsorted_id)}
              >
                &#x2713;
              </span>
            </span>
          )}
        </div>
        <select
          name="selected_project_for_unsorted"
          class="min-h-11 min-w-0 w-full flex-1 cursor-pointer rounded-md border border-gray-300 bg-white px-3 py-2 text-base text-gray-800 focus:ring-2 focus:ring-blue-500 focus:outline-none sm:text-sm"
          value={selectedProject.value}
          onChange={event => selectedProject.value = event.currentTarget.value}
          required
        >
          <option value="">Choose project</option>
          <ProjectOptions projects={projects} />
        </select>
        <button type="submit" disabled={!selectedProject.value} class="min-h-11 shrink-0 cursor-pointer rounded-md bg-blue-600 px-3 py-2 text-sm text-white hover:bg-blue-700 focus:ring-2 focus:ring-blue-500 focus:ring-offset-2 focus:outline-none disabled:cursor-default disabled:opacity-50">
          Move
        </button>
      </form>
    </div>
  );
};

export function UnsortedDisplay({
  unsorteds,
  showUnsorted,
  projects,
  tasks,
  createUnsortedTask,
  setErrorMessage,
  isDemo,
}: UnsortedProps) {
  // Controller to show the delete button of unsorted tasks
  const idsToDelete: Signal<number[]> = useSignal([]);
  const showDeleteButton = useComputed(() => {
    const showState: { [key: number]: boolean } = {};
    if (!unsorteds.value) return showState;
    const allIds = unsorteds.value.map(item => item.unsorted_id);
    // If the id is exist on idsToDelete, then change its value to true
    allIds.forEach(id => {
      if (idsToDelete.value.includes(id)) showState[id] = true;
      else showState[id] = false;
    });
    return showState;
  });

  const addingTask = useSignal(false);
  const handleSubmit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (addingTask.value) return;
    const form = e.currentTarget as HTMLFormElement;
    const data = new FormData(form);
    addingTask.value = true;

    try {
      const saved = await createUnsortedTask({
        unsorted_title: String(data.get("unsorted_title") ?? ""),
        unsorted_desc: String(data.get("unsorted_desc") ?? ""),
        priority: String(data.get("priority") ?? ""),
        unsorted_due_date: String(data.get("unsorted_due_date") ?? ""),
      });
      if (saved) form.reset();
    } catch (error) {
      setErrorMessage(error instanceof Error ? error.message : "Could not save the unsorted task.");
    } finally {
      addingTask.value = false;
    }
  };

  const handleDelete = async (unsorted_id: number) => {
    try {
      // Handle demo mode early and exit
      if (isDemo) {
        unsorteds.value = unsorteds.value.filter(unsorted =>
          unsorted.unsorted_id !== unsorted_id
        );
        // Exit
        return;
      }

      const response = await fetch(`/unsorted-task/${unsorted_id}`, { method: "DELETE" });
      if (response.redirected) {
        window.location.replace(response.url);
      }
      const resp = await response.json();
      if (resp.success && resp.data.unsorted_id == unsorted_id) {
        unsorteds.value = unsorteds.value.filter(unsorted =>
          unsorted.unsorted_id !== unsorted_id
        );
      }
      if (!resp.success) setErrorMessage(resp.message);
    } catch (error) {
      console.log(error);
    }
  };

  const toggleUnsortedDoneStatus = async (checked: boolean, unsorted_id: number) => {
    try {
      // Handle demo mode early and exit
      if (isDemo) {
        unsorteds.value = unsorteds.value?.map(unsorted => {
          if (unsorted.unsorted_id == unsorted_id) {
            return { ...unsorted, is_done: checked };
          }
          return unsorted;
        });
        return;
      }

      const response = await fetch(`/unsorted-task/${unsorted_id}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ checked, unsorted_id }),
      });
      // if cookie failed
      if (response.redirected) {
        window.location.replace(response.url);
      }
      const resp = await response.json();
      // if success, update the the shown tasks and projects
      if (resp.success) {
        unsorteds.value = unsorteds.value?.map(unsorted => {
          if (unsorted.unsorted_id == unsorted_id) {
            return { ...unsorted, is_done: checked };
          }
          return unsorted;
        });
      }
      if (!resp.success) setErrorMessage(resp.message);
    } catch (error) {
      console.log(error);
    }
  }

  const handleAssignProject = async (e: Event) => {
    try {
      e.preventDefault();
      const target = e.target as HTMLFormElement;
      const formId = target.id;
      const unsorted_id = formId.split("-")[1];
      const selectElement = target.elements[0] as HTMLSelectElement;
      const project_id = selectElement.tagName === "SELECT" ? selectElement.value : "";

      // Handle demo mode early and exit
      if (isDemo) {
        const len = unsorteds.value.length;
        let unsorted = {} as UnsortedTask;
        for (let i = 0; i < len; i++) {
          if (unsorteds.value[i].unsorted_id == Number(unsorted_id)) {
            unsorted = unsorteds.value[i];
          }
        }
        const newTask = convertToTask(unsorted, Number(project_id), Number(unsorted_id));
        // Move it to the shown taks
        tasks.value = [newTask, ...tasks.value];
        // Move it to the project's tasks
        projects.value = projects.value?.map(project => {
          if (project.project_id === newTask.project_id) {
            return {
              ...project,
              to_dos_all: project.to_dos_all + 1,
              to_dos_done: project.to_dos_done + Number(newTask.is_done),
            };
          }
          return project;
        });
        // parse unsorted_id to number for comparison
        const unsortedIdNum = Number(unsorted_id);
        unsorteds.value = unsorteds.value?.filter(unsorted => unsorted.unsorted_id !== unsortedIdNum);
        // Exit
        return;
      }

      const response = await fetch(`/unsorted-task/${unsorted_id}/assign`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ unsorted_id, project_id }),
      });
      const resp = await response.json();
      if (resp.success) {
        const { task } = resp.data;
        // Move it to the shown taks
        tasks.value = [task, ...tasks.value];
        // Move it to the project's tasks
        projects.value = projects.value?.map(project => {
          if (project.project_id === task.project_id) {
            return {
              ...project,
              to_dos_all: project.to_dos_all + 1,
              to_dos_done: project.to_dos_done + task.is_done
            };
          }
          return project;
        });
        // parse unsorted_id to number for comparison
        const unsortedIdNum = Number(unsorted_id);
        // Remove it from unsorted tasks
        unsorteds.value = unsorteds.value?.filter(unsorted => unsorted.unsorted_id !== unsortedIdNum);
      }
      // If failed
      if (!resp.success) setErrorMessage(resp.message);
    } catch (error) {
      console.log(error);
    }
  };

  return (
    <div class="fixed top-1/2 left-1/2 z-11 pb-5 md:pb-0 max-h-[90dvh] w-9/10 -translate-1/2 overflow-y-auto rounded-xl border border-background bg-white shadow-lg h-fit md:max-w-2xl">
      <div class="flex items-center justify-start rounded-t-xl bg-linear-to-r from-hover to-background p-4 pr-16 sm:p-5 sm:pr-16">
        <h2 class="text-xl sm:text-2xl font-bold text-white">Unsorted Tasks</h2>
      </div>
      <span
        onClick={() => showUnsorted.value = false}
        class="absolute top-2 right-2 flex h-11 w-11 items-center justify-center cursor-pointer text-2xl font-extrabold text-white sm:top-5 sm:right-5 sm:h-auto sm:w-auto"
      >
        &#x2715;
      </span>

      <form
        id="newUnsorted"
        onSubmit={handleSubmit}
        class="p-4 flex min-w-0 flex-col gap-3"
      >
        <div class="flex gap-3">
          <input
            type="text"
            id="taskTitle"
            placeholder="Task Title"
            required
            name="unsorted_title"
            class="min-h-11 min-w-0 w-full text-base sm:min-h-0"
            style="flex: 2; padding: 8px; border: 1px solid #ccc; border-radius: 4px;"
          />
        </div>

        <textarea
          id="taskDesc"
          placeholder="Description"
          name="unsorted_desc"
          class="min-w-0 w-full text-base"
          style="padding: 8px; border: 1px solid #ccc; border-radius: 4px; resize: vertical; min-height: 60px;"
          required
        ></textarea>

        <div class="flex flex-col gap-3 items-stretch sm:flex-row sm:gap-4 sm:items-center">
          <label class="flex min-h-11 shrink-0 items-center gap-1.5 sm:min-h-0">
            <input
              type="checkbox"
              id="priority"
              name="priority"
              class="w-4 h-4"
            />
            <span>Priority?</span>
          </label>
          <input
            type="date"
            id="dueDate"
            name="unsorted_due_date"
            class="min-h-11 min-w-0 w-full text-base sm:min-h-0 sm:w-auto"
            style="padding: 8px; border: 1px solid #ccc; border-radius: 4px; flex: 1;"
            min={today}
            required
          />
          <button type="submit" disabled={addingTask.value} class="min-h-11 shrink-0 sm:min-h-0"
            style="background: #007bff; color: white; border: none; border-radius: 4px; padding: 8px 16px; cursor: pointer;">
            Add Task
          </button>
        </div>
      </form>

      <div class="w-9/10 mx-auto border-t border-gray-900"></div>

      <div class="max-h-100 p-4 sm:p-7.5 overflow-y-auto">
        {unsorteds.value && unsorteds.value.map((unsorted, i) => (
          <UnsortedTaskCard
            key={unsorted.unsorted_id}
            unsorted={unsorted}
            index={i}
            idsToDelete={idsToDelete}
            showDeleteButton={showDeleteButton.value}
            projects={projects}
            toggleUnsortedDoneStatus={toggleUnsortedDoneStatus}
            handleDelete={handleDelete}
            handleAssignProject={handleAssignProject}
          />
        ))}
      </div>

    </div>
  );
}

const ProjectOptions = ({ projects }: { projects: Signal<Project[]> }) => {
  return projects.value
    ?.filter((project: Project) => !project.is_done)
    .map((project: Project) => (
      <option key={project.project_id} value={project.project_id}>
        {project.project_title}
      </option>
    ));
}
