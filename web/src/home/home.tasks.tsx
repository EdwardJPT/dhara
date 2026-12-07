import { useSignal, useComputed, Signal, ReadonlySignal, useSignalEffect } from "@preact/signals";
import { useMemo, useRef } from "preact/hooks";

import { Calendar } from "./home.calendar.jsx";
import { TaskStatusCheckbox, taskDescriptionClass, taskTitleClass } from "./home.task";
import type { HomeTaskActions } from "./task-actions";

import {
  ALL,
  TaskFiltersPriority,
  TaskFiltersStatus,
  TaskFiltersTime,
  TaskSorter,
} from "../constants";

import {
  formattingDateTask,
  todayUserTimeZone,
} from "../utils";

import type { Project, Task } from "./types.ts";
import {
  TaskFilters,
  TaskPriorityValue,
  TaskStatusValue,
  TaskTimeValue,
} from "./home";
import { filterTasks } from "./utils";

const today = todayUserTimeZone();
const dateToday = new Date(today);

interface TasksProps {
  tasks: Signal<Task[]>;
  shownProjects: ReadonlySignal<Project[]>;
  taskFilters: Signal<TaskFilters>;
  projectObj: Signal<{ [key: number]: string }>;
  actions: HomeTaskActions;
  openTaskDetails: (taskId: number) => void;
  setErrorMessage: (message: string) => void;
}

type SortValue = (typeof TaskSorter)[keyof typeof TaskSorter];

interface TaskListItemProps {
  task: Task;
  index: number;
  projectTitle: string;
  isOverdue: boolean;
  today: string;
  actions: HomeTaskActions;
  openTaskDetails: (taskId: number) => void;
  setErrorMessage: (message: string) => void;
}

const TaskListItem = ({
  task,
  index,
  projectTitle,
  isOverdue,
  today,
  actions,
  openTaskDetails,
  setErrorMessage,
}: TaskListItemProps) => {
  return (
    <div
      id={`task-item-${task.task_id}`}
      class={`
        ${index % 2 == 0 ? "bg-[#e0fffd]" : ""}
        ${task.is_done ? "bg-pink-200 opacity-60" : ""}
        flex flex-wrap sm:flex-nowrap items-start px-3 sm:px-4 md:px-6 py-3 sm:py-4 min-h-25
        hover:${index % 2 == 0 ? "bg-[#e0fffd]" : "bg-white"} hover:opacity-100
        cursor-pointer snap-start
      `}
      onClick={() => openTaskDetails(task.task_id)}
    >
      <TaskStatusCheckbox
        id={`task-${task.task_id}`}
        task={task}
        actions={actions}
        setErrorMessage={setErrorMessage}
        class="mt-1 sm:mt-1.5 h-5 w-5 shrink-0 rounded"
      />

      <div class="ml-2 sm:ml-3 flex-1 min-w-0 sm:w-7/10 text-gray-900 group">
        <p class={taskTitleClass}>
          {task.task_title}&nbsp;
          {task.priority && (
            <span class="inline-flex items-center rounded-full bg-red-100 px-1.5 py-0.5 sm:p-1 text-[10px] sm:text-xs font-medium text-red-500 whitespace-nowrap">
              Priority
            </span>
          )}
        </p>
        <p class={`my-1 max-h-48 overflow-y-auto ${taskDescriptionClass}`}>
          {task.task_desc}
        </p>
        <div class="text-xs sm:text-base font-semibold text-[#828a99] flex flex-wrap sm:flex-row items-center gap-x-2 gap-y-1 group-hover:text-gray-500">
          Due: {formattingDateTask(task.due_date)}
          {isOverdue && (
            <form
              id="overdue-reschedule"
              class="w-full sm:w-auto"
              onSubmit={async event => {
                event.preventDefault();
                const dueDate = new FormData(event.currentTarget).get(`unsorted_due_date-${task.task_id}`);
                try {
                  await actions.setTaskDueDate(task.task_id, String(dueDate));
                } catch (error) {
                  setErrorMessage(error instanceof Error ? error.message : "Could not reschedule the task.");
                }
              }}
              onClick={(e) => e.stopPropagation()}
            >
              <div class="group relative flex min-w-0 flex-row items-center">
                <input
                  type="date"
                  id={`unsorted_due_date-${task.task_id}`}
                  name={`unsorted_due_date-${task.task_id}`}
                  class="min-h-11 min-w-0 p-1 sm:p-2 border border-solid border-gray-300 rounded flex-1 w-28 sm:min-h-0 sm:w-auto text-base"
                  required
                  min={today}
                  aria-label="Reschedule due date"
                />
                <button
                  type="submit"
                  class="min-h-11 min-w-11 cursor-pointer ml-1 sm:ml-2 text-lg sm:min-h-0 sm:min-w-0 sm:text-2xl font-extrabold text-background hover:text-white hover:bg-hover shrink-0"
                  aria-label="Submit new due date"
                >
                  &#x2713;
                </button>
                <span class="hidden max-w-full p-1 sm:p-2 z-10 bg-hover text-white w-max group-hover:flex text-xs sm:text-sm rounded absolute bottom-full mb-1">
                  Reschedule due date?
                </span>
              </div>
            </form>
          )}
        </div>
        {task.done_date > 0 && (
          <p class="mt-1 sm:mt-0 text-sm sm:text-base font-bold text-gray-500 wrap-break-words">
            DONE :{" "}
            {formattingDateTask(
              new Date(task.done_date * 1000).toLocaleDateString(
                "en-CA"
              )
            )}
          </p>
        )}
      </div>

      <div class="mt-2 sm:mt-0 pl-7 sm:pl-0 sm:ml-4 flex min-w-0 w-full sm:w-3/10 items-center justify-start sm:justify-end text-left sm:text-right text-sm sm:text-lg font-semibold text-gray-600 shrink-0 wrap-anywhere">
        {projectTitle}
      </div>
    </div>
  );
};

function loadPrevData(key: string): string {
  const stored = localStorage.getItem(key);
  if (stored !== null) {
    try {
      return JSON.parse(stored);
    } catch (e) {
      console.error(`Error parsing ${key}`, e);
    }
  }

  const randomNum = Math.random() >= 0.5;

  if (key === "filterDropdown") return randomNum ? String(randomNum) : "";
  if (key === "homeTaskList") return "dueToday";

  return "";
}

export function TaskDisplay({
  tasks,
  shownProjects,
  taskFilters,
  projectObj,
  actions,
  openTaskDetails,
  setErrorMessage,
}: TasksProps) {
  const defaultTaskList = useSignal(loadPrevData("homeTaskList"));
  useSignalEffect(() => {
    // Explicitly reading .value outside the condition forces Preact to track it
    const currentTaskList = defaultTaskList.value;
    localStorage.setItem("homeTaskList", JSON.stringify(currentTaskList));
  });

  const showFilterDropdown = useSignal(Boolean(loadPrevData("filterDropdown")));
  useSignalEffect(() => {
    // Explicitly reading .value outside the condition forces Preact to track it
    const currentDropdown = showFilterDropdown.value;
    localStorage.setItem("filterDropdown", JSON.stringify(currentDropdown));
  });

  // Helper function to load initial sorter
  const getInitialSortCategory = () => {
    const storedSorter = localStorage.getItem("taskSorter");
    if (storedSorter) {
      try {
        return JSON.parse(storedSorter);
      } catch (e) {
        console.error("Failed to parse stored task sorter from LocalStorage", e);
      }
    }
    return TaskSorter.Skip;
  };

  const sortCategory: Signal<SortValue> = useSignal(getInitialSortCategory());

  // Sync back to Local Storage whenever sortCategory changes
  useSignalEffect(() => {
    localStorage.setItem("taskSorter", JSON.stringify(sortCategory.value));
  });

  const sortFunctions = useMemo(
    () => ({
      [TaskSorter.DueDateAsc]: (a: Task, b: Task) => {
        return new Date(a.due_date).getTime() - new Date(b.due_date).getTime();
      },
      [TaskSorter.DueDateDesc]: (a: Task, b: Task) => {
        return new Date(b.due_date).getTime() - new Date(a.due_date).getTime();
      },
      [TaskSorter.DoneDateAsc]: (a: Task, b: Task) => {
        return (
          new Date(a.done_date).getTime() - new Date(b.done_date).getTime()
        );
      },
      [TaskSorter.DoneDateDesc]: (a: Task, b: Task) => {
        return (
          new Date(b.done_date).getTime() - new Date(a.done_date).getTime()
        );
      },
      [TaskSorter.Priority]: (a: Task, b: Task) => {
        return Number(b.priority) - Number(a.priority);
      },
    }),
    []
  );

  const shownProjectIds = useComputed(() => new Set(shownProjects.value.map(project => project.project_id)));

  // Derived state - automatically updates when tasks or filters change
  const shownTasks = useComputed(() => {
    if (!tasks.value) return [];

    const filters = taskFilters.value;
    // An explicit scope stays selected if finishing a task hides its project card.
    const scopedTasks = filters.selectedProject === ALL
      ? tasks.value.filter(task => shownProjectIds.value.has(task.project_id))
      : tasks.value.filter(task => task.project_id === Number(filters.selectedProject));
    const result = filterTasks(scopedTasks, filters, todayUserTimeZone());

    if (!sortCategory.value) return result;
    return [...result].sort(sortFunctions[sortCategory.value]);
  });

  // Effect so that when we have a lot of tasks, when change the value of shownTasks
  // it would automatically scroll to the first unfinished/finished task
  const scrollContainerRef = useRef<HTMLDivElement>(null);
  useSignalEffect(() => {
    let taskTarget;

    // if the user sort the task based on done_date of the task,
    // scroll to the first finished task
    if (sortCategory.value === "doneDateAsc" || sortCategory.value === "doneDateDesc") {
      taskTarget = shownTasks.value.find(task => task.is_done);
    }
    // if the user sort the task based on due_date of the task or priority,
    // scroll to the first unfinished task
    else {
      taskTarget = shownTasks.value.find(task => !task.is_done);
    }

    if (taskTarget) {
      const targetId = `task-item-${taskTarget.task_id}`;

      // setTimeout ensures the DOM has painted before we try to scroll
      setTimeout(() => {
        const container = scrollContainerRef.current;
        const targetElement = document.getElementById(targetId);

        if (container && targetElement) {
          // Calculate the exact top position of the target relative to the container
          const containerRect = container.getBoundingClientRect();
          const targetRect = targetElement.getBoundingClientRect();

          // Current scroll position + distance from the top of the container to the target
          const scrollPos = container.scrollTop + (targetRect.top - containerRect.top);

          // Scroll to the specific div
          container.scrollTo({ top: scrollPos, behavior: 'smooth' });
        }
      }, 10);
    }
  });

  const showCalendar = useSignal(false);

  return (
    <div class="mx-auto flex w-full min-w-0 flex-col items-center px-1 sm:px-6 lg:max-w-7xl lg:px-8">
      <div class="w-full min-w-0 md:px-4 lg:px-0">
        <div
          class={`${showFilterDropdown.value ? "mb-0" : "mb-2"} mt-5 flex flex-col items-center gap-2 md:flex-row md:flex-wrap md:justify-between`}
        >
          <div class="flex min-w-0 max-w-full flex-col md:flex-1">
            <h2 class="mb-2 w-full justify-center flex flex-row flex-wrap items-center text-center text-base md:text-xl font-medium text-gray-700 md:mb-0 md:justify-start">
              <span
                onClick={() => (showCalendar.value = !showCalendar.value)}
                class="flex min-h-11 min-w-11 items-center justify-center cursor-pointer text-xl group relative sm:min-h-0 sm:min-w-0"
              >
                <img src="/static/images/calendar.svg" alt="" class="h-4 w-4 mr-2 fill-background" />
                <span class="hidden font-normal bg-background text-nowrap text-white absolute text-base py-1 px-2 left-5 group-hover:block">
                  Click to show calendar
                </span>
              </span>
              Task List&nbsp;
              {taskFilters.value.selectedProject == ALL ? (
                <div class="flex items-center font-normal text-hover text-base md:text-xl">
                  (
                  <span
                    onClick={() => {
                      defaultTaskList.value = "dueToday";
                      taskFilters.value = {
                        selectedProject: ALL,
                        priority: ALL,
                        status: ALL,
                        time: TaskFiltersTime.Today,
                      };
                    }}
                    class={`${defaultTaskList.value === "dueToday"
                      && taskFilters.value.time === TaskFiltersTime.Today
                      ? "font-extrabold text-base md:text-xl"
                      : "font-normal text-base md:text-lg"
                      } cursor-pointer text-background hover:underline`}
                  >
                    Due Today
                  </span>
                  /
                  <span
                    onClick={() => {
                      defaultTaskList.value = "allTasks";
                      taskFilters.value = {
                        selectedProject: ALL,
                        priority: ALL,
                        status: ALL,
                        time: ALL,
                      };
                    }}
                    class={`${defaultTaskList.value === "allTasks"
                      ? "font-extrabold text-base md:text-xl"
                      : "font-normal text-base md:text-lg"
                      } cursor-pointer text-background hover:underline`}
                  >
                    All Tasks
                  </span>
                  )
                </div>
              ) : (
                <span
                  onClick={() => {
                    taskFilters.value = {
                      ...taskFilters.value,
                      selectedProject: ALL,
                      time: defaultTaskList.value === "allTasks"
                        ? ALL : TaskFiltersTime.Today,
                    };
                  }}
                  class="min-w-0 max-w-full cursor-pointer text-base md:text-xl text-background wrap-anywhere"
                >
                  (&#x2715;
                  {projectObj.value[Number(taskFilters.value.selectedProject)]
                    ? projectObj.value[Number(taskFilters.value.selectedProject)]
                    : taskFilters.value.selectedProject}
                  )
                </span>
              )}
            </h2>
          </div>

          <div class="mb-2 flex max-w-full shrink-0 flex-row flex-wrap items-center justify-center gap-2 md:mb-0 md:gap-0">
            <button
              onClick={() =>
                (showFilterDropdown.value = !showFilterDropdown.value)
              }
              class="flex min-h-11 w-30 cursor-pointer flex-row items-center justify-center text-center text-base hover:underline sm:min-h-0 md:mr-5"
            >
              <img src="/static/images/filter2.png" alt="" class="h-4 w-4" />
              <span class="w-full px-2 py-2 text-center text-ellipsis text-nowrap sm:py-3">
                &nbsp;Filters
              </span>
            </button>
            <div class="flex min-w-0 w-30 cursor-pointer flex-row items-center justify-center text-center text-base hover:underline md:mr-5">
              <img src="/static/images/sort.png" alt="" class="h-4 w-2.5 sm:h-5 sm:w-3" />
              <select
                onChange={(e) =>
                  (sortCategory.value = e.currentTarget.value as SortValue)
                }
                value={sortCategory.value}
                id="tasksSorterPriority"
                name="tasksSorterPriority"
                class="min-h-11 min-w-0 w-full px-2 py-2 text-center text-ellipsis text-nowrap text-base sm:min-h-0 sm:py-3 md:w-35"
                aria-label="Sort tasks by"
              >
                <option value={TaskSorter.Skip} disabled selected>
                  Sort by
                </option>
                <option value={TaskSorter.DueDateAsc}>
                  Due Date &#8599;
                </option>
                <option value={TaskSorter.DueDateDesc}>
                  Due Date &#8600;
                </option>
                <option value={TaskSorter.DoneDateAsc}>
                  Done Date &#8599;
                </option>
                <option value={TaskSorter.DoneDateDesc}>
                  Done Date &#8600;
                </option>
                <option value={TaskSorter.Priority}>Priority</option>
              </select>
            </div>
          </div>
        </div>

        {showFilterDropdown.value && (
          <div class="mb-4 sm:mb-0 flex w-full flex-col justify-center items-stretch gap-2 sm:flex-row sm:items-center sm:gap-0 md:justify-end">
            <div class="flex min-w-0 w-full cursor-pointer flex-col items-center justify-center text-base sm:w-30">
              <label class="text-nowrap text-ellipsis">Priority</label>
              <select
                onChange={(e) =>
                (taskFilters.value = {
                  ...taskFilters.value,
                  priority: e.currentTarget.value as TaskPriorityValue,
                })
                }
                value={taskFilters.value.priority}
                id="tasksFilterPriority"
                name="tasksFilterPriority"
                class="border-border min-w-0 w-full rounded-sm border px-2 py-3 text-center text-nowrap text-ellipsis"
              >
                <option value={TaskFiltersPriority.Priority}>
                  Priority only
                </option>
                <option value={TaskFiltersPriority.ALL} selected>
                  All
                </option>
              </select>
            </div>
            <div class="flex min-w-0 w-full cursor-pointer flex-col items-center justify-center text-base sm:w-30">
              <label class="text-nowrap text-ellipsis">Status</label>
              <select
                onChange={(e) =>
                (taskFilters.value = {
                  ...taskFilters.value,
                  status: e.currentTarget.value as TaskStatusValue,
                })
                }
                value={taskFilters.value.status}
                id="tasksFilterStatus"
                name="tasksFilterStatus"
                class="border-border min-w-0 w-full rounded-sm border px-2 py-3 text-center text-nowrap text-ellipsis"
              >
                <option value={TaskFiltersStatus.ALL} selected>
                  All
                </option>
                <option value={TaskFiltersStatus.Unfinished}>Unfinished</option>
                <option value={TaskFiltersStatus.Finished}>Finished</option>
                <option value={TaskFiltersStatus.Overdue}>Overdue</option>
              </select>
            </div>
            <div class="flex min-w-0 w-full cursor-pointer flex-col items-center justify-center text-base sm:w-30">
              <label class="text-nowrap text-ellipsis">Time Range</label>
              <select
                onChange={(e) =>
                (taskFilters.value = {
                  ...taskFilters.value,
                  time: e.currentTarget.value as TaskTimeValue,
                })
                }
                value={taskFilters.value.time}
                id="tasksFilterTime"
                name="tasksFilterTime"
                class="border-border min-w-0 w-full rounded-sm border px-2 py-3 text-center text-nowrap text-ellipsis"
              >
                <option value={TaskFiltersTime.Today} selected>
                  Today
                </option>
                <option value={TaskFiltersTime.ThisWeek}>
                  This Week
                </option>
                <option value={TaskFiltersTime.SevenDays}>
                  Next 7 Days
                </option>
                <option value={TaskFiltersTime.ThisMonth}>
                  This Month
                </option>
                <option value={TaskFiltersTime.ThirtyDays}>
                  Next 30 Days
                </option>
                <option value={TaskFiltersTime.ThisQuarter}>
                  This Quarter
                </option>
                <option value={TaskFiltersTime.ThisYear}>
                  This Year
                </option>
                <option value={TaskFiltersTime.ALL}>
                  All
                </option>
              </select>
            </div>
          </div>
        )}

        <div
          class={`${showCalendar.value ? "mb-0" : "mb-5"} m-auto md:mx-0 text-background w-fit`}
        >
          Showing {shownTasks.value.length} tasks
        </div>

        {showCalendar.value && (
          <Calendar
            tasks={tasks}
            shownTasks={shownTasks}
            taskFilters={taskFilters}
          />
        )}

        <div class="overflow-hidden rounded-lg bg-white shadow">
          <div
            ref={scrollContainerRef}
            class="max-h-[calc(100vh-100px)] snap-y snap-mandatory divide-y divide-gray-200 overflow-y-auto bg-white"
          >
            {shownTasks.value.length > 0 && shownTasks.value.map((task, i) => (
              <TaskListItem
                key={`task-${task.task_id}`}
                task={task}
                index={i}
                projectTitle={projectObj.value[task.project_id]}
                isOverdue={!task.is_done && new Date(task.due_date) < dateToday}
                today={today}
                actions={actions}
                openTaskDetails={openTaskDetails}
                setErrorMessage={setErrorMessage}
              />
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
