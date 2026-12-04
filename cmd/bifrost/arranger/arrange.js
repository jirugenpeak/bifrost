"use strict";

const displaySelect = document.querySelector("#display");
const stage = document.querySelector("#stage");
const macScreen = document.querySelector("#mac");
const windowsScreen = document.querySelector("#windows");
const seam = document.querySelector("#seam");
const alignment = document.querySelector("#offset");
const save = document.querySelector("#save");
const feedback = document.querySelector("#feedback");
const directions = [...document.querySelectorAll("[data-side]")];
let monitors;
let remote;
let side = "left";
let geometry;

const clamp = (n, low, high) => Math.min(high, Math.max(low, n));
const horizontal = () => side === "left" || side === "right";

function draw() {
    const local = monitors.find(monitor => monitor.ID === displaySelect.value).Display;
    const width = stage.clientWidth;
    const height = stage.clientHeight;
    const scale = Math.min(width * 0.91 / (local.Width + remote.Width),
                           height * 0.89 / (local.Height + remote.Height));
    const mac = {w: local.Width * scale, h: local.Height * scale};
    const win = {w: remote.Width * scale, h: remote.Height * scale};
    const isHorizontal = horizontal();
    const macLength = isHorizontal ? mac.h : mac.w;
    const winLength = isHorizontal ? win.h : win.w;
    const minOverlap = Math.min(macLength, winLength, 18);
    const low = minOverlap - winLength;
    const high = macLength - minOverlap;
    const offset = low + (high - low) * Number(alignment.value) / 1000;

    if (isHorizontal) {
        mac.x = (width - mac.w - win.w) / 2 + (side === "left" ? win.w : 0);
        win.x = side === "left" ? mac.x - win.w : mac.x + mac.w;
        mac.y = (height - (Math.max(mac.h, offset + win.h) - Math.min(0, offset))) / 2 - Math.min(0, offset);
        win.y = mac.y + offset;
    } else {
        mac.y = (height - mac.h - win.h) / 2 + (side === "above" ? win.h : 0);
        win.y = side === "above" ? mac.y - win.h : mac.y + mac.h;
        mac.x = (width - (Math.max(mac.w, offset + win.w) - Math.min(0, offset))) / 2 - Math.min(0, offset);
        win.x = mac.x + offset;
    }

    const start = Math.max(0, offset);
    const end = Math.min(macLength, offset + winLength);
    const fraction = (n, length) => clamp(Math.round(n * 10000 / length), 0, 10000);
    geometry = {
        mac, win, low, high, macLength, winLength,
        layout: {
            display: displaySelect.value,
            side,
            local: {start: fraction(start, macLength), end: fraction(end, macLength)},
            remote: {start: fraction(start - offset, winLength), end: fraction(end - offset, winLength)}
        }
    };
    position(macScreen, mac);
    position(windowsScreen, win);
    position(seam, isHorizontal
        ? {x: (side === "left" ? mac.x : win.x) - 2, y: mac.y + start, w: 4, h: end - start}
        : {x: mac.x + start, y: (side === "above" ? mac.y : win.y) - 2, w: end - start, h: 4});
    directions.forEach(button => button.setAttribute("aria-pressed", String(button.dataset.side === side)));
}

function position(element, rect) {
    Object.assign(element.style, {
        left: rect.x + "px", top: rect.y + "px", width: rect.w + "px", height: rect.h + "px"
    });
}

function setOffset(offset) {
    const range = geometry.high - geometry.low;
    alignment.value = range <= 0 ? 500 : clamp(Math.round(1000 * (offset - geometry.low) / range), 0, 1000);
    draw();
}

function changeSide(nextSide) {
    feedback.textContent = "";
    side = nextSide;
    alignment.value = 500;
    draw();
}

async function start() {
    const response = await fetch("layout");
    if (!response.ok) throw new Error("Could not load the displays.");
    const data = await response.json();
    monitors = data.mac;
    remote = data.remote;
    for (const monitor of monitors) {
        const label = monitor.Primary ? "Primary" : "External " + monitor.ID;
        displaySelect.add(new Option(label + " · " + monitor.Display.Width + " × " + monitor.Display.Height, monitor.ID));
    }
    displaySelect.value = data.layout.display;
    if (!displaySelect.value) displaySelect.selectedIndex = 0;
    side = data.layout.side;
    draw();
    setOffset((data.layout.local.start * geometry.macLength - data.layout.remote.start * geometry.winLength) / 10000);
    save.disabled = false;
    directions.forEach(button => button.addEventListener("click", () => changeSide(button.dataset.side)));
    displaySelect.addEventListener("change", () => changeSide(side));
    alignment.addEventListener("input", () => {
        feedback.textContent = "";
        draw();
    });
    new ResizeObserver(draw).observe(stage);

    let grab;
    windowsScreen.addEventListener("pointerdown", event => {
        const bounds = stage.getBoundingClientRect();
        grab = {x: event.clientX - bounds.left - geometry.win.x, y: event.clientY - bounds.top - geometry.win.y};
        windowsScreen.setPointerCapture(event.pointerId);
    });
    windowsScreen.addEventListener("pointermove", event => {
        if (!grab) return;
        feedback.textContent = "";
        const bounds = stage.getBoundingClientRect();
        const x = event.clientX - bounds.left - grab.x;
        const y = event.clientY - bounds.top - grab.y;
        const {mac, win} = geometry;
        const dx = (x + win.w / 2 - (mac.x + mac.w / 2)) / (mac.w + win.w);
        const dy = (y + win.h / 2 - (mac.y + mac.h / 2)) / (mac.h + win.h);
        side = Math.abs(dx) >= Math.abs(dy) ? (dx < 0 ? "left" : "right") : (dy < 0 ? "above" : "below");
        draw();
        setOffset(horizontal() ? y - geometry.mac.y : x - geometry.mac.x);
    });
    windowsScreen.addEventListener("lostpointercapture", () => { grab = undefined; });
    save.addEventListener("click", saveLayout);
}

async function saveLayout() {
    save.disabled = true;
    try {
        const response = await fetch("layout", {
            method: "POST",
            headers: {"Content-Type": "application/json"},
            body: JSON.stringify(geometry.layout)
        });
        if (!response.ok) throw new Error((await response.text()).trim());
        feedback.textContent = "Saved. Pause and resume Bifrost to apply the arrangement.";
    } catch (error) {
        feedback.textContent = error.message;
    } finally {
        save.disabled = false;
    }
}

start().catch(error => { feedback.textContent = error.message; });
