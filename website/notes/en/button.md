Use **Default** for ordinary actions in a form or a dialog footer. **Primary** marks
the one action the screen exists for; keep it to one per view. **Secondary** is the
quieter filled button for the action that sits beside a primary one.

**Danger**, **Warning**, **Success** and **Info** carry meaning, not decoration.
Reach for them when the action's outcome is the point, not to make a button stand
out; emphasis belongs to **Primary**.

`.Outline()` and `.Text()` are modifiers, so they keep the variant's color and drop
the fill: outline for a bordered action on a busy surface, text for an inline
button that should read as part of the sentence. **Link** is navigation, not an
action.

A disabled button keeps its meaning: it stays in the accessibility tree, is skipped
by Tab, and keeps its label.
