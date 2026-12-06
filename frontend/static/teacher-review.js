const taskPicker = document.querySelector(".teacher-review-page .review-task-picker");
const currentTask = taskPicker?.querySelector('[aria-current="page"]');
if (taskPicker && currentTask) {
    function keepCurrentTaskInView() {
        const pickerBounds = taskPicker.getBoundingClientRect();
        const taskBounds = currentTask.getBoundingClientRect();
        if (taskBounds.left < pickerBounds.left || taskBounds.right > pickerBounds.right) {
            taskPicker.scrollLeft += taskBounds.left - pickerBounds.left - (pickerBounds.width - taskBounds.width) / 2;
        }
    }

    keepCurrentTaskInView();
    window.addEventListener("resize", keepCurrentTaskInView);
}
