import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

export default defineConfig({
    base: "./",
    build: {
        outDir: "../static/solve-board/dist",
        emptyOutDir: true,
        rollupOptions: {
            input: {
                "solve-board": fileURLToPath(new URL("./src/solve-board.js", import.meta.url)),
                "task-math": fileURLToPath(new URL("./src/task-math.js", import.meta.url)),
            },
            output: {
                entryFileNames: "[name].js",
            },
        },
    },
});
