"""Verify geometric styling and stroke widths in the saved board scene."""

import os

from playwright.sync_api import expect, sync_playwright

from board_browser import BoardFixture, ORIGIN, STATUS, open_menu


def check_shape_style(browser):
    page = browser.new_page(viewport={"width": 1200, "height": 800})
    fixture = BoardFixture()
    fixture.attach(page)
    page.goto(ORIGIN + "/solve/")
    page.get_by_role("button", name="Второе задание").click()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    bounds = page.locator(".excalidraw__canvas.interactive").bounding_box()
    x, y = bounds["x"] + 300, bounds["y"] + 170

    page.mouse.click(x - 50, y)
    page.keyboard.press("2")
    page.mouse.move(x, y)
    page.mouse.down()
    page.mouse.move(x + 100, y + 80, steps=4)
    page.mouse.up()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    rectangle, = (element for element in fixture.elements.values() if element["type"] == "rectangle")
    assert rectangle["roughness"] == 0, rectangle

    thickness = page.get_by_role("slider", name="Толщина линии")
    expect(thickness).to_be_visible()
    expect(page.locator("label:has([data-testid=opacity]) + .board-stroke-controls")).to_be_visible()
    plus = page.get_by_role("button", name="Увеличить толщину на 1")
    minus = page.get_by_role("button", name="Уменьшить толщину на 1")
    initial_width = int(thickness.input_value())
    plus.click()
    expect(thickness).to_have_value(str(initial_width + 1))
    minus.click()
    expect(thickness).to_have_value(str(initial_width))
    thickness.press("End")
    expect(plus).to_be_disabled()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    assert fixture.elements[rectangle["id"]]["strokeWidth"] == int(thickness.get_attribute("max"))

    open_menu(page)
    expect(page.get_by_text("Библиотека", exact=True)).not_to_be_visible()
    expect(page.get_by_text("Помощь", exact=True)).not_to_be_visible()
    expect(page.locator("button.help-icon")).not_to_be_visible()
    expect(page.locator(".board-menu-content .board-stroke-controls")).to_have_count(0)
    page.keyboard.press("Escape")
    page.mouse.click(x - 50, y)
    page.keyboard.press("4")
    min_width = int(thickness.get_attribute("min"))
    thickness.press("Home")
    page.mouse.move(x + 150, y)
    page.mouse.down()
    page.mouse.move(x + 245, y + 100, steps=4)
    page.mouse.up()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    ellipse, = (element for element in fixture.elements.values() if element["type"] == "ellipse")
    assert ellipse["roughness"] == 0 and ellipse["strokeWidth"] == min_width, ellipse

    persisted_rectangle = fixture.elements[rectangle["id"]]
    fixture.elements[rectangle["id"]] = {**persisted_rectangle, "roughness": 2}
    old_seq = fixture.seq
    page.reload()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    bounds = page.locator(".excalidraw__canvas.interactive").bounding_box()
    page.mouse.click(bounds["x"] + 250, bounds["y"] + 170)
    page.keyboard.press("Control+a")
    expect(thickness).to_have_attribute("aria-valuetext", "Разная толщина")
    expect(page.locator('fieldset:has(input[name="sloppiness"])')).not_to_be_visible()
    assert fixture.seq == old_seq

    thickness.scroll_into_view_if_needed()
    slider = thickness.bounding_box()
    slider_x, slider_y = slider["x"], slider["y"] + slider["height"] / 2
    page.mouse.move(slider_x + slider["width"] - 8, slider_y)
    page.mouse.down()
    page.mouse.move(slider_x + slider["width"] / 2, slider_y, steps=4)
    page.mouse.up()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    chosen_width = int(thickness.input_value())
    assert 1 < chosen_width < 16
    assert all(fixture.elements[item["id"]]["strokeWidth"] == chosen_width for item in (rectangle, ellipse))
    assert fixture.elements[rectangle["id"]]["roughness"] == 0
    assert fixture.seq == old_seq + 1


def check_mobile_style(browser):
    page = browser.new_page(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
    fixture = BoardFixture()
    fixture.attach(page)
    page.goto(ORIGIN + "/solve/")
    page.get_by_role("button", name="Второе задание").click()
    expect(page.locator(STATUS)).to_have_text("Доска синхронизирована")
    page.locator('label:has([data-testid="toolbar-freedraw"])').tap()
    page.get_by_role("button", name="Изменить", exact=True).tap()
    thickness = page.get_by_role("slider", name="Толщина линии")
    expect(thickness).to_be_visible()
    initial_width = int(thickness.input_value())
    page.get_by_role("button", name="Увеличить толщину на 1").tap()
    expect(thickness).to_have_value(str(initial_width + 1))
    expect(page.get_by_test_id("opacity")).to_be_visible()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth + 1")
    page.close()


if __name__ == "__main__":
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(channel=os.environ.get("PLAYWRIGHT_CHANNEL"))
        check_shape_style(browser)
        check_mobile_style(browser)
        browser.close()
    print("Saved geometric style and stroke width checks passed")
