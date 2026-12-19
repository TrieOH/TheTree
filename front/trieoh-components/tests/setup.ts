// jsdom's UA stylesheet hides [popover] (display: none) but jsdom has no
// showPopover(), so popover panels never open and focus() on anything inside
// them is refused. Show them, as an open popover would be in a browser.
const style = document.createElement("style");
style.textContent = "[popover] { display: block; }";
document.head.append(style);
