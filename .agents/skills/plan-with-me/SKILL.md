---
name: plan-with-me
description: Interview the user about a plan, decision or idea until nothing important is left assumed, and record the words and decisions that come out of it. Use when the user says "plan this with me", "think this through with me", "interview me", "question me" or "challenge this".
---

# Plan with me

1. **Prepare.** Read `CONTEXT.md`, the related ADRs and the code involved. Look facts up yourself; only ask the user for decisions.

2. **Ask one question at a time**, starting with the one most other answers depend on. Keep it short, use a concrete example, and give your recommended answer with the reason. Wait for the reply, then choose the next question from it.

3. **Push back** when:
   - An answer goes against the code, an ADR or an earlier answer.
   - A word is vague, or means something else in `CONTEXT.md`. Suggest one exact word.
   - A case is missing: errors, permissions, old data, two things happening at once, undoing it.

4. **Finish** when no open question would change the plan. Sum up the decisions in a short list and ask if it's right. Build nothing before the user says yes.

5. **Record it**, after that yes:
   - **New or changed words** go in `CONTEXT.md`: what the word means, never how it's built.
   - **A decision** gets an ADR only if it's hard to undo, would surprise someone later, and had a real alternative. Offer it first, and copy the format of the newest one in `docs/adr/`.
