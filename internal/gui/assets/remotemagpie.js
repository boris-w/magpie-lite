window.remoteMagpieRows = async function (p, at, live) {
  if (!live()) return;
  const d = draft;
  const [l, c] = tick(t("With the provider serving it there"), !!d.upstreamProviders);
  l.classList.add("upstream-providers");
  c.onchange = () => { d.upstreamProviders = c.checked; d.onUpstreamProviders?.(); };
  at.before(...field(t("Model names"), l));
  at.remove();
};
