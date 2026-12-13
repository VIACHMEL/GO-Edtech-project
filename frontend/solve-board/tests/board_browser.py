"""Run with Python Playwright after building the board bundle."""

import json
import os
import re
import struct
import zlib
from pathlib import Path
from urllib.parse import urlparse

from playwright.sync_api import expect, sync_playwright

ORIGIN = "http://127.0.0.1:8099"
STATIC_ROOT = Path(__file__).resolve().parents[2] / "static"
STATUS = "#solve-board-status"


def png_image():
    def chunk(name, data):
        return struct.pack(">I", len(data)) + name + data + struct.pack(">I", zlib.crc32(name + data))

    header = struct.pack(">IIBBBBB", 80, 40, 8, 6, 0, 0, 0)
    scanline = b"\0" + b"\xd0\x10\x30\xff" * 80
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", zlib.compress(scanline * 40)) + chunk(b"IEND", b"")


class BoardFixture:
    def __init__(self, can_edit=True):
        self.can_edit = can_edit
        self.files = {}
        self.connections = {}
        self.elements = {}
        self.seq = 0
        self.block_uploads = False
        self.downloads = []

    def attach(self, page):
        page.route(ORIGIN + "/**", self.http)
        page.route_web_socket(re.compile(r".*/ws/boards/12$"), lambda conn: self.socket(page, conn))

    def http(self, route):
        path = urlparse(route.request.url).path
        if path == "/solve/":
            route.fulfill(content_type="text/html; charset=utf-8", body='''<!doctype html>
                <meta name="viewport" content="width=device-width, initial-scale=1">
                <link rel="stylesheet" href="/static/styles.css">
                <h2 id="solve-task-title">Второе задание</h2>
                <div id="solve-task-prompt"><p>Условие для совместной доски.</p></div>
                <div id="solve-pin-action"></div>
                <div id="solve-board" data-current-index="0"></div>
                <div id="solve-board-navigation-status"></div>
                <button data-task-index="1">Второе задание</button>
                <script type="application/json" id="variant-data">
                    {"id":9,"tasks":[{}, {"id":34,"board":{"id":12,"ws_path":"/ws/boards/12"}}]}
                </script>
                <script>
                    document.querySelector('[data-task-index="1"]').addEventListener("click", () => {
                        const board = document.getElementById("solve-board");
                        board.dataset.currentIndex = "1";
                        board.dispatchEvent(new Event("solve:task-changed"));
                    });
                </script>
                <script type="module" src="/static/solve-board/dist/solve-board.js?v=fixture"></script>''')
        elif path == "/static/solve-board/dist/solve-board.js" and not urlparse(route.request.url).query:
            # Simulate the unversioned entry still cached from a different build.
            route.fulfill(content_type="text/javascript", body="export {};")
        elif path.startswith("/static/"):
            route.fulfill(path=STATIC_ROOT / path.removeprefix("/static/"))
        elif path.startswith("/api/v1/boards/12/files/"):
            file_id = path.rsplit("/", 1)[1]
            if route.request.method == "PUT":
                if self.block_uploads:
                    route.abort()
                    return
                self.files[file_id] = route.request.post_data_buffer
                route.fulfill(status=204)
            else:
                self.downloads.append(file_id)
                if file_id not in self.files:
                    route.fulfill(status=404)
                else:
                    route.fulfill(content_type="image/png", body=self.files[file_id])
        else:
            route.fulfill(status=404)

    def socket(self, page, conn):
        self.connections[page] = conn
        conn.send(json.dumps({"type": "snapshot", "draft_owner": 3, "seq": self.seq,
                              "can_edit": self.can_edit, "elements": list(self.elements.values())}))

        def receive(raw):
            op = json.loads(raw)
            changed = op["payload"]["elements"]
            assert all(item.get("fileId") in self.files for item in changed if item["type"] == "image")
            self.seq += 1
            self.elements.update((item["id"], item) for item in changed)
            frame = {"type": "delta", "draft_owner": 3, "seq": self.seq, "can_edit": True, "elements": changed}
            for peer in self.connections.values():
                peer.send(json.dumps({**frame, "ack_op_id": op["op_id"]} if peer == conn else frame))

        conn.on_message(receive)


def open_menu(page):
    page.get_by_role("button", name="Меню доски", exact=True).click()
    expect(page.locator(".board-menu-content")).to_be_visible()


def check_board(browser):
    fixture = BoardFixture()
    sender = browser.new_page(viewport={"width": 1200, "height": 800})
    viewer = browser.new_page(viewport={"width": 820, "height": 1180}, has_touch=True, is_mobile=True)
    viewer.add_init_script("HTMLElement.prototype.requestFullscreen = undefined")
    errors = []
    for page in (sender, viewer):
        page.on("pageerror", lambda error: errors.append(str(error)))
        fixture.attach(page)
        page.goto(ORIGIN + "/solve/")
        page.get_by_role("button", name="Второе задание").click()
        expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")

    for page in (sender, viewer):
        board = page.locator(".board-editor").bounding_box()
        canvas = page.locator(".solve-board-canvas").bounding_box()
        assert abs(board["height"] - canvas["height"]) <= 2, (board, canvas)
        expect(page.locator(".board-footer, .board-toolbar, .default-sidebar-trigger:visible")).to_have_count(0)
        expand = page.get_by_role("button", name="На весь экран").bounding_box()
        assert expand["x"] >= board["x"] + board["width"] - 80 and expand["y"] <= board["y"] + 30
    open_menu(sender)
    expect(sender.get_by_role("button", name="Загрузить изображение")).to_be_visible()
    sender.get_by_role("button", name="Библиотека", exact=True).click()
    expect(sender.locator(".default-sidebar")).to_be_visible()
    sender.locator(".default-sidebar .sidebar__close").click()
    expect(sender.locator(".default-sidebar")).not_to_be_visible()
    sender.locator('input[type="file"]').set_input_files({"name": "invalid.svg", "mimeType": "image/svg+xml", "buffer": b"<svg/>"})
    expect(sender.get_by_text("Выберите изображение PNG или JPEG.")).to_be_visible()
    fixture.block_uploads = True
    png = png_image()
    sender.locator('input[type="file"]').set_input_files({"name": "drawing.png", "mimeType": "image/png", "buffer": png})
    expect(sender.get_by_role("button", name="Повторить сохранение")).to_be_visible()
    assert not fixture.files and not fixture.elements
    fixture.block_uploads = False
    sender.reload()
    sender.get_by_role("button", name="Повторить сохранение").click()
    expect(sender.locator(STATUS)).to_have_text("Доска синхронизирована")
    assert list(fixture.files.values()) == [png]
    file_id = next(iter(fixture.files))
    assert any(element["fileId"] == file_id for element in fixture.elements.values())

    open_menu(viewer)
    expect(viewer.get_by_role("button", name="Скачать доску как SVG")).to_be_enabled()
    with viewer.expect_download() as svg_file:
        viewer.get_by_role("button", name="Скачать доску как SVG").tap()
    assert b"data:image/png;base64," in svg_file.value.path().read_bytes()
    assert fixture.downloads == [file_id]
    open_menu(viewer)
    with viewer.expect_download() as png_file:
        viewer.get_by_role("button", name="Скачать доску как PNG").tap()
    assert png_file.value.path().read_bytes().startswith(png[:8])

    open_menu(viewer)
    viewer.locator(".board-zoom").get_by_role("button", name="Увеличить масштаб").tap()
    expect(viewer.locator(".board-zoom output")).to_have_text("125%")
    expect(viewer.locator(".board-menu-content").get_by_role("button", name="Добавить на доску")).to_be_visible()
    viewer.keyboard.press("Escape")
    expect(viewer.locator(".board-menu-content")).not_to_be_visible()
    viewer.get_by_role("button", name="На весь экран").tap()
    expect(viewer.locator(".board-editor")).to_have_attribute("data-expanded", "true")
    expect(viewer.get_by_role("button", name="Свернуть доску")).to_be_visible()
    open_menu(viewer)
    viewer.locator(".board-editor").get_by_role("button", name="Добавить на доску").tap()
    sender_pin = sender.locator("#solve-pin-action").get_by_role("button", name="Показать на доске")
    expect(sender_pin).to_be_enabled()
    open_menu(viewer)
    pin = viewer.locator(".board-editor").get_by_role("button", name="Показать на доске")
    expect(pin).to_be_enabled()
    condition = [element for element in fixture.elements.values() if element.get("customData", {}).get("taskCondition") == 34]
    assert condition and all(not element["locked"] for element in condition)
    pin.tap()
    assert [element for element in fixture.elements.values() if element.get("customData", {}).get("taskCondition") == 34] == condition

    original = condition[0]
    sender_pin.click()
    surface = sender.locator(".excalidraw__canvas.interactive")
    bounds = surface.bounding_box()
    center_x = bounds["x"] + bounds["width"] / 2
    center_y = bounds["y"] + bounds["height"] / 2
    sender.mouse.move(center_x, center_y)
    sender.mouse.down()
    sender.mouse.move(center_x + 45, center_y + 25, steps=5)
    sender.mouse.up()
    expect(sender.locator(STATUS)).to_have_text("Доска синхронизирована")
    moved = fixture.elements[original["id"]]
    assert moved["x"] > original["x"] and moved["y"] > original["y"]

    sender_pin.click()
    open_menu(sender)
    zoom = int(sender.locator(".board-zoom output").inner_text().rstrip("%")) / 100
    sender.keyboard.press("Escape")
    sender.mouse.click(center_x, center_y)
    corner_x = center_x + moved["width"] * zoom / 2
    corner_y = center_y + moved["height"] * zoom / 2
    sender.mouse.move(corner_x, corner_y)
    sender.mouse.down()
    sender.mouse.move(corner_x - 45, corner_y - 20, steps=5)
    sender.mouse.up()
    expect(sender.locator(STATUS)).to_have_text("Доска синхронизирована")
    resized = fixture.elements[original["id"]]
    assert resized["width"] < moved["width"] and resized["height"] < moved["height"]

    sender.get_by_role("button", name="На весь экран").click()
    expect(sender.get_by_role("button", name="Свернуть доску")).to_be_visible()
    assert sender.locator(".board-editor").evaluate("(panel) => document.fullscreenElement === panel")
    open_menu(sender)
    sender.locator(".board-editor").get_by_role("button", name="Показать на доске").click()
    assert sender.locator(".board-editor").evaluate("(panel) => document.fullscreenElement === panel")
    sender.get_by_role("button", name="Свернуть доску").click()
    expect(sender.get_by_role("button", name="На весь экран")).to_be_visible()

    with viewer.expect_response(lambda response: response.request.method == "PUT" and response.status == 204):
        viewer.locator(".board-editor").evaluate("""(panel, png) => {
            const data = new DataTransfer();
            data.items.add(new File([Uint8Array.from(png)], "clipboard.png", {type: "image/png"}));
            panel.querySelector(".solve-board-canvas").dispatchEvent(new ClipboardEvent("paste",
                {clipboardData: data, bubbles: true, cancelable: true}));
        }""", list(png))
    expect(viewer.locator(STATUS)).to_have_text("Доска синхронизирована")
    assert any(element["fileId"] != file_id and not element.get("customData") for element in fixture.elements.values())
    viewer.keyboard.press("Escape")
    expect(viewer.locator(".board-editor")).to_have_attribute("data-expanded", "false")

    fixture.elements[original["id"]] = {**resized, "locked": True, "customData": {"taskCondition": 34}}
    sender.reload()
    expect(sender.locator(STATUS)).to_have_text("Доска синхронизирована")
    open_menu(sender)
    expect(sender.get_by_role("button", name="Разблокировать условие")).to_have_count(0)
    expect(sender.locator(STATUS)).to_have_text("Доска синхронизирована")
    unlocked = fixture.elements[original["id"]]
    assert not unlocked["locked"] and unlocked["fileId"] == resized["fileId"]
    assert all(unlocked[key] == resized[key] for key in ("x", "y", "width", "height"))
    assert not errors, errors


def check_readonly_board(browser):
    page = browser.new_page(viewport={"width": 1200, "height": 800})
    fixture = BoardFixture(can_edit=False)
    fixture.attach(page)
    page.goto(ORIGIN + "/solve/")
    page.get_by_role("button", name="Второе задание").click()
    expect(page.locator(STATUS)).to_have_text("Только просмотр · На доске пока нет записей")
    expect(page.get_by_role("button", name="Загрузить изображение")).to_have_count(0)
    expect(page.get_by_role("button", name="Добавить на доску")).to_have_count(0)
    expect(page.get_by_role("radio", name="Прямоугольник")).to_have_count(0)
    expect(page.locator("#solve-board input[type=file]")).to_have_count(0)
    viewport = page.get_by_role("region", name=re.compile("Просмотр доски"))
    viewport.focus()
    viewport.press("ArrowRight")
    expect(viewport).to_be_focused()
    open_menu(page)
    expect(page.get_by_role("button", name="Загрузить изображение")).to_have_count(0)
    page.get_by_role("button", name="Увеличить масштаб", exact=True).click()
    expect(page.locator(".board-zoom output")).to_have_text("125%")
    assert fixture.seq == 0
    page.close()


def check_load_recovery(browser):
    page = browser.new_page()
    BoardFixture().attach(page)
    entry = (STATIC_ROOT / "solve-board/dist/solve-board.js").read_text(encoding="utf-8")
    editor_asset = re.search(r'import\("\./(assets/[^"\n]+\.js)"\)', entry)[1]
    editor_url = f"{ORIGIN}/static/solve-board/dist/{editor_asset}"
    def abort_editor(route):
        route.abort()

    page.route(editor_url, abort_editor)
    page.goto(ORIGIN + "/solve/")
    page.get_by_role("button", name="Второе задание").click()
    expect(page.get_by_text("Не удалось загрузить редактор доски.")).to_be_visible()
    page.unroute(editor_url, abort_editor)
    page.get_by_role("button", name="Обновить страницу").click()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    page.close()


if __name__ == "__main__":
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(channel=os.environ.get("PLAYWRIGHT_CHANNEL"))
        check_readonly_board(browser)
        check_load_recovery(browser)
        check_board(browser)
        browser.close()
    print("Browser board checks passed")
