(() => {
    const canvas = document.getElementById("statistics-chart");
    const source = document.getElementById("statistics-chart-data");
    const legend = document.getElementById("statistics-legend");
    if (!canvas || !source || !legend) return;

    const values = JSON.parse(source.textContent);
    const context = canvas.getContext("2d");
    if (!context || !values.length) return;
    const dashboard = Boolean(canvas.closest(".ref-statistics"));
    const series = new Map();
    for (const point of values) {
        if (!series.has(point.subject)) series.set(point.subject, []);
        series.get(point.subject).push(point);
    }
    if (dashboard && series.size === 1) legend.classList.add("visually-hidden");
    const days = [...new Set(values.map(point => point.day))].sort();
    canvas.dataset.singleDay = String(days.length === 1);
    const dates = new Map(days.map(day => [day, Date.parse(day)]));
    const earliest = dates.get(days[0]);
    const duration = dates.get(days.at(-1)) - earliest;
    const shortDate = day => day.slice(8, 10) + "." + day.slice(5, 7);
    let selectedPoint = dashboard ? values.reduce((best, point) => point.percent >= best.percent ? point : best) : null;
    let projectedPoints = [];

    function tracePoints(points, x, y, start) {
        points.forEach((point, index) => {
            const currentX = x(point.day);
            const currentY = y(point.percent);
            if (index === 0) {
                context[start](currentX, currentY);
            } else if (dashboard) {
                const previous = points[index - 1];
                const previousX = x(previous.day);
                const center = (previousX + currentX) / 2;
                context.bezierCurveTo(center, y(previous.percent), center, currentY, currentX, currentY);
            } else {
                context.lineTo(currentX, currentY);
            }
        });
    }

    function draw() {
        const {width, height} = canvas.getBoundingClientRect();
        if (width < 80 || height < 80) return;
        const scale = window.devicePixelRatio || 1;
        canvas.width = Math.round(width * scale);
        canvas.height = Math.round(height * scale);
        context.setTransform(scale, 0, 0, scale, 0, 0);
        const css = getComputedStyle(canvas);
        const colors = ["--focus", "--success", "--attention"].map(key => css.getPropertyValue(key).trim());
        const bounds = {left: 44, top: 13, right: width - 22, bottom: height - 27};
        const x = day => duration === 0 ? (bounds.left + bounds.right) / 2 :
            bounds.left + (bounds.right - bounds.left) * (dates.get(day) - earliest) / duration;
        const y = percent => bounds.bottom - (bounds.bottom - bounds.top) * Math.max(0, Math.min(percent, 100)) / 100;
        projectedPoints = values.map(point => ({point, x: x(point.day), y: y(point.percent)}));
        context.font = '12px "Segoe UI", sans-serif';
        context.fillStyle = css.getPropertyValue("--text-secondary");
        context.strokeStyle = css.getPropertyValue("--border");
        context.lineWidth = 1;
        context.textBaseline = "middle";
        context.textAlign = "right";
        for (const tick of [0, 25, 50, 75, 100]) {
            context.beginPath();
            context.moveTo(bounds.left, y(tick));
            context.lineTo(bounds.right, y(tick));
            context.stroke();
            context.fillText(String(tick) + "%", bounds.left - 7, y(tick));
        }
        context.textAlign = "center";
        let lastLabel = -Infinity;
        const lastDay = days.at(-1);
        for (const day of days) {
            const position = x(day);
            if (day === lastDay || (position - lastLabel >= 58 && x(lastDay) - position >= 58)) {
                context.fillText(shortDate(day), position, height - 9);
                lastLabel = position;
            }
        }
        legend.replaceChildren();
        let index = 0;
        for (const points of series.values()) {
            const color = colors[index % colors.length];
            const pointRadius = 3.5 + Math.min(series.size - index - 1, 2) * 2;
            index += 1;
            if (dashboard && points.length > 1) {
                const area = context.createLinearGradient(0, bounds.top, 0, bounds.bottom);
                area.addColorStop(0, color + "36");
                area.addColorStop(1, color + "08");
                context.fillStyle = area;
                context.beginPath();
                context.moveTo(x(points[0].day), bounds.bottom);
                tracePoints(points, x, y, "lineTo");
                context.lineTo(x(points.at(-1).day), bounds.bottom);
                context.fill();
            }
            context.strokeStyle = color;
            context.setLineDash(index % 2 === 0 ? [5, 3] : []);
            context.lineWidth = dashboard ? 3 : 2;
            context.beginPath();
            tracePoints(points, x, y, "moveTo");
            context.stroke();
            context.setLineDash([]);
            for (const point of points) {
                context.fillStyle = css.getPropertyValue("--surface");
                context.beginPath();
                context.arc(x(point.day), y(point.percent), pointRadius, 0, Math.PI * 2);
                context.fill();
                context.stroke();
            }
            const label = document.createElement("li");
            label.style.setProperty("--series-color", color);
            label.textContent = points[0].label;
            legend.append(label);
        }
        if (selectedPoint) {
            const position = x(selectedPoint.day);
            const value = y(selectedPoint.percent);
            const label = `${shortDate(selectedPoint.day)} · ${selectedPoint.percent}%`;
            context.fillStyle = colors[0];
            context.strokeStyle = colors[0];
            context.lineWidth = 1;
            context.setLineDash([3, 3]);
            context.beginPath();
            context.moveTo(position, value);
            context.lineTo(position, bounds.bottom);
            context.stroke();
            context.setLineDash([]);
            context.beginPath();
            context.arc(position, value, 5, 0, Math.PI * 2);
            context.fill();
            context.font = 'bold 13px "Segoe UI", sans-serif';
            const labelWidth = context.measureText(label).width + 20;
            const left = Math.max(2, Math.min(position - labelWidth / 2, width - labelWidth - 2));
            const top = Math.max(0, value - 40);
            context.beginPath();
            context.roundRect(left, top, labelWidth, 27, 6);
            context.fill();
            context.fillStyle = "#fff";
            context.textAlign = "center";
            context.fillText(label, left + labelWidth / 2, top + 13.5);
        }
    }

    const observer = new ResizeObserver(draw);
    observer.observe(canvas);
    new MutationObserver(draw).observe(document.documentElement, {attributes: true, attributeFilter: ["data-theme"]});
    if (dashboard) {
        canvas.addEventListener("pointermove", event => {
            if (!projectedPoints.length) return;
            const distance = item => Math.hypot(item.x - event.offsetX, item.y - event.offsetY);
            const closest = projectedPoints.reduce((best, item) => distance(item) < distance(best) ? item : best);
            if (selectedPoint !== closest.point) {
                selectedPoint = closest.point;
                draw();
            }
        });
    }
    draw();
})();
