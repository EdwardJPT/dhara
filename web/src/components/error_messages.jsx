export function ErrorMessage({
  errorMessage,
  setErrorMessage,
  containerClass = "h-40 w-9/10",
  messageClass = "text-center text-xl font-extrabold",
  reloadDelay = 2000,
}) {
  return (
    <div
      class={`fixed top-1/2 left-1/2 z-11 flex -translate-1/2 items-center justify-center rounded-md border border-background bg-background px-5 py-8 text-white shadow-lg md:w-fit ${containerClass}`}>
      <span
        onClick={() => {
          setErrorMessage("");
          setTimeout(() => { location.reload() }, reloadDelay);
        }}
        class="absolute top-2 right-2 cursor-pointer text-2xl font-extrabold text-white"
      >
        &#x2715;
      </span>
      <div class="flex flex-col items-center justify-center">
        <p class={messageClass}>
          {errorMessage}
        </p>
      </div>
    </div>
  );
}
