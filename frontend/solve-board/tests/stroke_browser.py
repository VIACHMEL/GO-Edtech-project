"""Check pressure samples saved by the bundled editor in Chromium."""

import os

from playwright.sync_api import expect, sync_playwright

from board_browser import BoardFixture, ORIGIN, STATUS


def draw_stroke(page, points, pointer_type):
    client = page.context.new_cdp_session(page)
    try:
        page.keyboard.press("p")
        for index, (x, y, pressure) in enumerate(points):
            event_type = "mousePressed" if index == 0 else "mouseMoved"
            client.send("Input.dispatchMouseEvent", {
                "type": event_type, "x": x, "y": y, "force": pressure,
                "button": "left", "buttons": 1, "pointerType": pointer_type,
            })
        client.send("Input.dispatchMouseEvent", {
            "type": "mouseReleased", "x": x, "y": y, "button": "left", "pointerType": pointer_type,
        })
    finally:
        client.detach()


def check_strokes(browser):
    page = browser.new_page(viewport={"width": 1200, "height": 800})
    fixture = BoardFixture()
    fixture.attach(page)
    page.goto(ORIGIN + "/solve/")
    page.get_by_role("button", name="Второе задание").click()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    canvas = page.locator(".excalidraw__canvas.interactive").bounding_box()
    x, y = canvas["x"] + 300, canvas["y"] + 170
    page.mouse.click(x - 50, y)
    page.keyboard.press("f")
    page.mouse.move(x - 40, y - 25)
    page.mouse.down()
    page.mouse.move(x + 170, y + 120, steps=4)
    page.mouse.up()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    frame, = (item for item in fixture.elements.values() if item["type"] == "frame")

    draw_stroke(page, [(x, y, .5), (x + 5, y + 15, .5), (x + 80, y + 30, .5)], "mouse")
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    mouse, = (item for item in fixture.elements.values() if item["type"] == "freedraw")
    assert mouse["frameId"] == frame["id"], mouse
    assert not mouse["simulatePressure"] and set(mouse["pressures"]) == {.5}, mouse
    assert len(mouse["points"]) == len(mouse["pressures"]) and mouse["points"][-1] != mouse["points"][-2], mouse

    draw_stroke(page, [(x, y + 70, .5), (x + 25, y + 75, .2), (x + 60, y + 90, .85)], "pen")
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    pen, = (item for item in fixture.elements.values() if item["type"] == "freedraw" and item["id"] != mouse["id"])
    assert not pen["simulatePressure"] and min(pen["pressures"]) < .3 < .8 < max(pen["pressures"]), pen
    assert len(pen["points"]) == len(pen["pressures"]) and pen["points"][-1] != pen["points"][-2], pen


if __name__ == "__main__":
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(channel=os.environ.get("PLAYWRIGHT_CHANNEL"))
        check_strokes(browser)
        browser.close()
    print("Mouse and pen pressure checks passed")
