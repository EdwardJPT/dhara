import { ReadonlySignal, useComputed, useSignal } from "@preact/signals";
import { useRef } from "preact/hooks";

import { ALL } from "../constants";
import { TaskRhythm } from "./home.rhythm";
import { TaskStatusCheckbox, taskDescriptionClass, taskTitleClass } from "./home.task";
import type { CreateUnsortedTask } from "./home.unsorted";
import type { HomeTaskActions } from "./task-actions";
import type { Project, Task } from "./types";

type FocusFilter = "unfinished" | "finished" | "priority";

const filterLabels = {
  unfinished: { heading: "To-do list", empty: "No unfinished tasks." },
  finished: { heading: "Finished tasks", empty: "No finished tasks yet." },
  priority: { heading: "Priority tasks", empty: "No priority tasks left." },
};

const textButton = "min-h-11 cursor-pointer text-left text-sm font-semibold text-background hover:underline sm:min-h-0";
const primaryButton = "min-h-11 cursor-pointer rounded-md bg-background px-4 py-2 text-sm font-semibold text-white hover:bg-hover disabled:opacity-60";
const field = "min-h-11 min-w-0 rounded-md border border-sky-200 bg-white px-3 py-2 text-base text-slate-800";
const dialogClass = "m-auto max-h-[85dvh] w-[calc(100%-2rem)] max-w-md overflow-y-auto rounded-xl border border-sky-200 bg-white p-5 text-slate-800 shadow-lg backdrop:bg-slate-900/45";

interface FocusProps {
  tasks: ReadonlySignal<Task[]>;
  scopeProjects: ReadonlySignal<Project[]>;
  selectedProject: ReadonlySignal<number | string>;
  setSelectedProject: (projectId: number | string) => void;
  projectTitles: ReadonlySignal<Record<number, string>>;
  pinnedTaskId: ReadonlySignal<number | null>;
  pinTask: (taskId: number) => void;
  actions: HomeTaskActions;
  openTaskDetails: (taskId: number) => void;
  setErrorMessage: (message: string) => void;
  createUnsortedTask: CreateUnsortedTask;
  openUnsorted: () => void;
}

function compareToDos(a: Task, b: Task) {
  return Number(b.priority) - Number(a.priority)
    || Number(!a.due_date) - Number(!b.due_date)
    || a.due_date.localeCompare(b.due_date);
}

export function FocusDisplay({
  tasks, scopeProjects, selectedProject, setSelectedProject, projectTitles, pinnedTaskId, pinTask,
  actions, openTaskDetails, setErrorMessage, createUnsortedTask, openUnsorted,
}: FocusProps) {
  const filter = useSignal<FocusFilter>("unfinished");
  const choice = useSignal("");
  const chooseDialog = useRef<HTMLDialogElement>(null);
  const ideaDialog = useRef<HTMLDialogElement>(null);
  const savingIdea = useSignal(false);
  const ideaError = useSignal("");
  const notice = useSignal("");

  const scopedTasks = useComputed(() => {
    const projectId = selectedProject.value;
    if (projectId !== ALL) return tasks.value.filter(task => task.project_id === Number(projectId));
    const projectIds = new Set(scopeProjects.value.map(project => project.project_id));
    return tasks.value.filter(task => projectIds.has(task.project_id));
  });
  const unfinished = useComputed(() => scopedTasks.value.filter(task => !task.is_done).sort(compareToDos));
  const finished = useComputed(() => scopedTasks.value.filter(task => task.is_done).sort((a, b) => b.done_date - a.done_date));
  const priorityLeft = useComputed(() => unfinished.value.filter(task => task.priority));
  const priorityTotal = useComputed(() => scopedTasks.value.filter(task => task.priority).length);
  const focus = unfinished.value.find(task => task.task_id === pinnedTaskId.value) ?? unfinished.value[0];
  const focusReason = focus?.task_desc.trim() || (focus?.task_id !== pinnedTaskId.value && focus?.priority ? "Priority task" : "");
  const total = scopedTasks.value.length;
  const percent = total ? Math.round(finished.value.length / total * 100) : 0;

  let shown = filter.value === "finished" ? finished.value : filter.value === "priority" ? priorityLeft.value : unfinished.value;
  if (focus && shown.includes(focus) && shown[0] !== focus) {
    shown = [focus, ...shown.filter(task => task !== focus)];
  }

  const stats = [
    { id: "finished", label: "Finished", count: finished.value.length },
    { id: "unfinished", label: "Unfinished", count: unfinished.value.length },
    { id: "priority", label: "Priority left", count: priorityLeft.value.length },
  ] as const;

  const saveIdea = async (event: SubmitEvent) => {
    event.preventDefault();
    if (savingIdea.value) return;
    const form = event.currentTarget as HTMLFormElement;
    const title = String(new FormData(form).get("idea") ?? "").trim();
    if (!title) {
      ideaError.value = "Enter an idea to save.";
      return;
    }
    savingIdea.value = true;
    ideaError.value = "";

    try {
      const saved = await createUnsortedTask({
        unsorted_title: title,
        unsorted_desc: "",
        priority: "",
        unsorted_due_date: "",
      });
      if (saved) {
        form.reset();
        ideaDialog.current?.close();
        notice.value = "Idea saved to Unsorted Tasks.";
      }
    } catch (error) {
      ideaError.value = error instanceof Error ? error.message : "Could not save the idea.";
    } finally {
      savingIdea.value = false;
    }
  };

  return (
    <>
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-2xl font-semibold text-slate-800">Focus</h2>
        <div class="flex min-w-0 items-center gap-2 text-sm font-medium text-slate-700">
          <label for="focus-project">Project</label>
          <select
            id="focus-project"
            class={field}
            value={String(selectedProject.value)}
            onChange={event => {
              const value = event.currentTarget.value;
              setSelectedProject(value === ALL ? ALL : Number(value));
            }}
          >
            <option value={ALL}>All projects</option>
            {scopeProjects.value.map(project => (
              <option key={project.project_id} value={project.project_id}>{project.project_title}</option>
            ))}
          </select>
        </div>
      </div>

      <div class="grid items-start gap-4 md:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <section class="min-w-0 rounded-xl border border-sky-100 bg-white p-4 shadow-sm sm:p-5" aria-labelledby="focus-list-heading">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-x-3">
            <h3 id="focus-list-heading" class="text-lg font-semibold text-slate-800">{filterLabels[filter.value].heading}</h3>
            {filter.value !== "unfinished" && (
              <button type="button" class={textButton} onClick={() => filter.value = "unfinished"}>Show to-dos</button>
            )}
          </div>
          <ul id="focus-task-list" class="max-h-[65dvh] overflow-y-auto">
            {shown.map(task => (
              <li key={task.task_id} class={`flex min-w-0 items-start gap-3 border-t border-sky-100 px-2 py-3 ${task === focus ? "rounded-md bg-sky-50" : ""}`}>
                <TaskStatusCheckbox task={task} actions={actions} setErrorMessage={setErrorMessage} class="mt-1 size-5 shrink-0 cursor-pointer accent-background" />
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                    <button type="button" class={`min-w-0 max-w-full cursor-pointer text-left hover:underline ${taskTitleClass} ${task.is_done ? "line-through" : ""}`} onClick={() => openTaskDetails(task.task_id)}>
                      {task.task_title}
                    </button>
                    {task.priority && <span class="rounded-full bg-red-100 px-2 py-0.5 text-xs font-medium text-red-800">Priority</span>}
                    {task === focus && <span class="rounded-full bg-sky-100 px-2 py-0.5 text-xs font-medium text-background">In focus</span>}
                  </div>
                  {task.task_desc.trim() && <p class={`mt-1 line-clamp-2 ${taskDescriptionClass}`}>{task.task_desc}</p>}
                  <p class="mt-1 text-xs font-medium text-slate-600 wrap-anywhere sm:text-sm">{projectTitles.value[task.project_id]}</p>
                </div>
              </li>
            ))}
          </ul>
          {!shown.length && <p class="py-2 text-sm text-slate-600">{filterLabels[filter.value].empty}</p>}
        </section>

        <div class="grid min-w-0 gap-4">
          <section class="min-w-0 rounded-xl border border-sky-200 bg-sky-50 p-4 shadow-sm sm:p-5" aria-labelledby="focus-progress-heading">
            <div class="mb-2 flex flex-wrap items-baseline justify-between gap-x-3">
              <h3 id="focus-progress-heading" class="text-lg font-semibold text-slate-800">Task progress</h3>
              <p class="text-sm font-semibold text-background">{total ? `${percent}% complete` : "No tasks yet"}</p>
            </div>
            <progress
              class="mb-4 block h-2 w-full appearance-none overflow-hidden rounded-full bg-sky-100 [&::-moz-progress-bar]:bg-background [&::-webkit-progress-bar]:bg-sky-100 [&::-webkit-progress-value]:rounded-full [&::-webkit-progress-value]:bg-background"
              value={finished.value.length}
              max={total || 1}
              aria-label="Finished tasks"
            />
            <div class="grid grid-cols-3 gap-2">
              {stats.map(stat => (
                <button
                  type="button"
                  key={stat.id}
                  aria-pressed={filter.value === stat.id}
                  aria-controls="focus-task-list"
                  class={`flex min-h-18 min-w-0 cursor-pointer flex-col justify-center gap-1 rounded-lg border p-2 text-left hover:border-background hover:bg-sky-100 ${filter.value === stat.id ? "border-background bg-sky-100" : "border-sky-200 bg-white"} ${stat.id === "priority" ? "text-amber-800" : "text-background"}`}
                  onClick={() => filter.value = stat.id}
                >
                  <span class="flex flex-wrap items-baseline gap-x-1 text-xl leading-none font-semibold tabular-nums sm:text-2xl">
                    {stat.count}
                    {stat.id === "priority" && <span class="text-xs font-medium">of {priorityTotal.value}</span>}
                  </span>
                  <span class="text-xs font-semibold wrap-anywhere">{stat.label}</span>
                </button>
              ))}
            </div>

            <div class="mt-4 border-t border-sky-200 pt-3">
              <div class="mb-1 flex flex-wrap items-center justify-between gap-x-3">
                <h4 class="text-sm font-semibold text-slate-700">In focus</h4>
                {focus && <button type="button" class={textButton} onClick={() => {
                  choice.value = String(focus.task_id);
                  chooseDialog.current?.showModal();
                }}>Change focus</button>}
              </div>
              {focus ? (
                <>
                  <button type="button" class="cursor-pointer text-left text-sm font-semibold text-background wrap-anywhere hover:underline" onClick={() => openTaskDetails(focus.task_id)}>{focus.task_title}</button>
                  {focusReason && <p class="mt-1 line-clamp-2 text-sm text-slate-600 wrap-anywhere">{focusReason}</p>}
                </>
              ) : <p class="text-sm text-slate-600">No unfinished tasks to focus on.</p>}
            </div>

            <div class="mt-4 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-sky-200 pt-3">
              <button type="button" class={textButton} onClick={() => {
                notice.value = "";
                ideaError.value = "";
                ideaDialog.current?.showModal();
              }}>+ Save an idea for later</button>
              <button type="button" class={textButton} onClick={openUnsorted}>View unsorted tasks</button>
            </div>
            <p class="text-sm text-slate-700" role="status">{notice.value}</p>
          </section>
          <TaskRhythm finishedTasks={finished} />
        </div>
      </div>

      <dialog ref={chooseDialog} class={dialogClass} aria-labelledby="choose-focus-heading">
        <form class="flex flex-col gap-3" onSubmit={event => {
          event.preventDefault();
          const task = unfinished.value.find(task => String(task.task_id) === choice.value);
          if (!task) return;
          pinTask(task.task_id);
          chooseDialog.current?.close();
        }}>
          <h3 id="choose-focus-heading" class="text-lg font-semibold">Choose a focus task</h3>
          <label for="focus-task-choice" class="text-sm font-medium">Unfinished task</label>
          <select id="focus-task-choice" class={field} required value={choice.value} onChange={event => choice.value = event.currentTarget.value}>
            {unfinished.value.map(task => <option key={task.task_id} value={task.task_id}>
              {selectedProject.value === ALL ? `${task.task_title} (${projectTitles.value[task.project_id]})` : task.task_title}
            </option>)}
          </select>
          <div class="flex flex-wrap justify-end gap-3">
            <button type="button" class={textButton} onClick={() => chooseDialog.current?.close()}>Cancel</button>
            <button type="submit" class={primaryButton}>Set focus</button>
          </div>
        </form>
      </dialog>

      <dialog ref={ideaDialog} class={dialogClass} aria-labelledby="save-idea-heading" onCancel={event => {
        if (savingIdea.value) event.preventDefault();
      }}>
        <form class="flex flex-col gap-3" onSubmit={saveIdea}>
          <h3 id="save-idea-heading" class="text-lg font-semibold">Save an idea for later</h3>
          <p class="text-sm text-slate-600">Ideas are saved to Unsorted Tasks.</p>
          <label for="focus-idea" class="text-sm font-medium">Idea</label>
          <input id="focus-idea" name="idea" class={field} type="text" maxLength={160} required />
          {ideaError.value && <p class="text-sm text-red-700" role="alert">{ideaError.value}</p>}
          <div class="flex flex-wrap justify-end gap-3">
            <button type="button" class={textButton} disabled={savingIdea.value} onClick={() => ideaDialog.current?.close()}>Cancel</button>
            <button type="submit" class={primaryButton} disabled={savingIdea.value}>Save idea</button>
          </div>
        </form>
      </dialog>
    </>
  );
}
