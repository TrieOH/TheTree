---
name: improve-architecture
description: Find the places where the code's structure makes work harder, suggest the best few, and plan the one the user picks.
disable-model-invocation: true
---

# Improve architecture

1. **Pick where to look.** Use the area the user named. If they named none, check the git history for the files that change most. Read `CONTEXT.md` and the ADRs for that area.

2. **Look for real friction:**
   - Understanding one thing means jumping between many small files.
   - A module is as complicated to use as the code inside it.
   - One change means editing several places.
   - Something is hard to test without knowing its insides.
   - A layer or interface that could be deleted without making its callers more complicated.

3. **Suggest at most three, best first.** For each: the files, the problem in plain words with a real example from the code, the change, and what gets easier. Say so if one goes against an ADR. If nothing is worth changing, say that. Then ask which one to work on.

4. **Plan the one they pick.** Ask one question at a time, with your recommended answer. Look facts up yourself; only ask about decisions.

Change no code until the user agrees to the plan.
