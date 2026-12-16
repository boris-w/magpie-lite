// The first row can already be there from library?glance=1, while
// the page is still moving. Wait for the full read and the tab to
// come to rest before measuring a row or clicking a switch.
async function openLibrary(page, open = () => page.locator('button[data-view="library"]').click()) {
  const [read] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/api/library") && r.request().method() === "GET"),
    open(),
  ]);
  await read.finished();
  await page.locator("#view-library .lib-body:not(.lib-skel)").evaluate(async (body) => {
    await document.fonts.ready;
    await Promise.all(body.getAnimations().map((a) => a.finished.catch(() => {})));
  });
}

module.exports = { openLibrary };
