---
name: prove-bug
description: Reproduce a bug consistently, prove its cause, then prove the fix. Use when something is broken, failing, flaky or slow, or the user asks to debug or diagnose it.
---

# Prove the bug

A cause you can't reproduce is a guess. Call it a guess until it's proven.

1. **Reproduce it.** Get one command that fails because of this bug, with the same symptom the user saw, not another error nearby. A failing test is best; a script or request against the local stack also works. Don't touch production without asking.

2. **Make it consistent.** Run it several times. If it only fails sometimes, find what it depends on (time, order, data, concurrency) and control it until it fails every time. If you can't, measure how often it fails, such as 12 of 100 runs. Then cut away everything the failure doesn't need.

3. **Prove the cause.** Write down the likely causes, and what you would see if each were true. Test one at a time, changing one thing. The cause is proven when you can turn the bug on and off by changing only that.

4. **Fix it and prove the fix.** Keep the reproduction as a test, and see it fail without the fix and pass with it. For a bug that only fails sometimes, run it enough times that the old failure rate would have shown up. Run the original steps again, then remove any debugging code.

5. **Report** the cause, the command that reproduces it, and its result before and after. Leave secrets out of anything you show.

**If you can't reproduce it, stop before fixing.** Say what you tried, what you suspect, and what you need: data, logs, access, or more logging where it happens.
