(() => {
    const canvas = document.getElementById("statistics-chart");
    const source = document.getElementById("statistics-chart-data");
    const legend = document.getElementById("statistics-legend");
    if (!canvas || !source || !legend) return;

    const values = JSON.parse(source.textContent);
    const context = canvas.getContext("2d");
    if (!context || !values.length) return;
    const series = new Map();
    const days = [];
    for (const point of values) {
        if (!series.has(point.subject)) series.set(point.subject, []);
        series.get(point.subject).push(point);
        if (days.at(-1) !== point.day) days.push(point.day);
    }
    const dayIndex = new Map(days.map((day, index) => [day, index]));
    const shortDate = day => day.slice(8, 10) + "." + day.slice(5, 7);

    function draw() {
        const {width, height} = canvas.getBoundingClientRect();
        if (width < 80 || height < 80) return;
        const scale = window.devicePixelRatio || 1;
        canvas.width = Math.round(width * scale);
        canvas.height = Math.round(height * scale);
        context.setTransform(scale, 0, 0, scale, 0, 0);
        const css = getComputedStyle(canvas);
        const colors = ["--focus", "--success", "--attention"].map(key => css.getPropertyValue(key).trim());
        const bounds = {left: 33, top: 13, right: width - 22, bottom: height - 27};
        const x = index => days.length === 1 ? (bounds.left + bounds.right) / 2 :
            bounds.left + (bounds.right - bounds.left) * index / (days.length - 1);
        const y = percent => bounds.bottom - (bounds.bottom - bounds.top) * Math.max(0, Math.min(percent, 100)) / 100;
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
            context.fillText(String(tick), bounds.left - 7, y(tick));
        }
        context.textAlign = "center";
        const labelStep = Math.max(1, Math.ceil(days.length / Math.max(2, Math.floor(width / 76))));
        for (const [index, day] of days.entries()) {
            if (index % labelStep === 0) context.fillText(shortDate(day), x(index), height - 9);
        }
        legend.replaceChildren();
        let index = 0;
        for (const points of series.values()) {
            const color = colors[index++ % colors.length];
            context.strokeStyle = color;
            context.lineWidth = 2;
            context.beginPath();
            points.forEach((point, i) => context[i === 0 ? "moveTo" : "lineTo"](x(dayIndex.get(point.day)), y(point.percent)));
            context.stroke();
            for (const point of points) {
                context.fillStyle = css.getPropertyValue("--surface");
                context.beginPath();
                context.arc(x(dayIndex.get(point.day)), y(point.percent), 3.5, 0, Math.PI * 2);
                context.fill();
                context.stroke();
            }
            const label = document.createElement("li");
            label.style.setProperty("--series-color", color);
            label.textContent = points[0].label;
            legend.append(label);
        }
    }

    const observer = new ResizeObserver(draw);
    observer.observe(canvas);
    new MutationObserver(draw).observe(document.documentElement, {attributes: true, attributeFilter: ["data-theme"]});
    draw();
})();
