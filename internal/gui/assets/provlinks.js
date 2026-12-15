window.setFolds = (v, end) => {
  for (const d of v.querySelectorAll(end ? "details[data-found]" : "details:not([open]):not([hidden])")) {
    if (end) delete d.dataset.found, d.open = false;
    else if ([...d.querySelectorAll(".row:not(.set-miss)")].some((r) => !r.closest("[hidden]"))) d.open = d.dataset.found = true;
  }
};
