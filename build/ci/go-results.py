"""Summarize Go's JSON stream while keeping output for failed tests."""
import collections
import json
import os
import sys

totals = collections.Counter()
messages = collections.defaultdict(list)
packages = 0
for line in sys.stdin:
    event = json.loads(line)
    package, test = event.get("Package", ""), event.get("Test", "")
    key = (package, test)
    action = event["Action"]
    if action == "output":
        messages[key].append(event["Output"])
    elif action == "build-output":
        print(event["Output"], end="")
    elif action in ("pass", "fail", "skip"):
        output = messages.pop(key, [])
        if action == "fail" or not test:
            print("".join(output), end="", flush=True)
        if not test:
            packages += 1
        elif "/" not in test:
            totals[action] += 1

summary = (f"Go · {packages} packages · {totals['pass']} passed · "
           f"{totals['skip']} skipped · {totals['fail']} failed (top-level tests)")
print(summary)
with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as report:
    print(summary, file=report)
if not totals["pass"] or totals["fail"]:
    sys.exit(1)
