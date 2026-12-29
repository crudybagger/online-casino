"""Non-production browser smoke check. Only targets the local Compose stack."""
import os
import re
import secrets
from playwright.sync_api import expect, sync_playwright


def smoke():
    base = f"http://127.0.0.1:{int(os.getenv('BOARD_PORT', '8091'))}"
    email = f"smoke-{secrets.token_hex(8)}@example.invalid"
    password = secrets.token_urlsafe(24)
    errors = []
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
        page = browser.new_page(viewport={"width": 1280, "height": 900})
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.goto(base)
        expect(page.locator("#welcome")).to_be_visible()
        page.get_by_label("Email address").fill(email)
        page.get_by_label("Password", exact=True).fill(password)
        page.locator("#continue").click()
        expect(page.locator("#welcome")).to_be_visible()
        page.get_by_role("checkbox").nth(0).check()
        page.get_by_role("checkbox").nth(1).check()
        page.locator("#continue").click()
        expect(page.locator("#balance")).to_have_text("10,000")
        expect(page.locator(".cards article")).to_have_count(3)
        page.locator("#wallet").click()
        page.get_by_text("Confirm top-up").click()
        expect(page.locator("#balance")).to_have_text("11,000")
        page.locator(".primary[href='#slots']").click()
        # Avoid submitting across a deadline in the shared demo room.
        expect(page.locator("#time")).to_have_text(re.compile(r"^([5-9]|1[0-9]|20)s$"), timeout=25000)
        page.locator("#place").click()
        expect(page.locator("#balance")).to_have_text("10,990")
        page.locator("#bets").click()
        expect(page.locator("#personal")).to_contain_text("Spin")
        page.locator("#avatar").click()
        expect(page.locator("#account-detail")).to_have_text(email)
        page.get_by_text("Sign out", exact=True).click()
        expect(page.locator("#welcome")).to_be_visible()
        assert page.request.get(base + "/api/v1/board-state").status == 401
        page.set_viewport_size({"width": 375, "height": 800})
        page.locator("#switch-mode").click()
        assert page.evaluate("document.body.scrollWidth <= window.innerWidth")
        page.get_by_label("Email address").fill(email)
        page.get_by_label("Password", exact=True).fill(password)
        page.locator("#continue").click()
        expect(page.locator(".cards article")).to_have_count(3)
        page.locator("#bets").click()
        expect(page.locator("#personal")).to_contain_text("Spin")
        assert page.request.get(base + "/api/v1/report.csv?checkout=success").status == 403
        assert not errors, errors
        browser.close()
    print("Desktop signup, play, logout, mobile login and report gate passed.")


if __name__ == "__main__":
    smoke()
