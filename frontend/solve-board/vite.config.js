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
                // The lazy editor and the versioned entry share this module. Keep
                // it hashed so the editor never imports the unversioned entry URL.
                manualChunks: {
                    "board-session": [fileURLToPath(new URL("./src/board-session.js", import.meta.url))],
                },
            },
        },
    },
});
