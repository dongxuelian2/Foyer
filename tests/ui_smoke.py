"""Run the Foyer browser smoke test on Linux with Go, Playwright and Chromium."""

import os
from pathlib import Path
import subprocess
import tempfile

from playwright.sync_api import sync_playwright


def main():
    src = Path(__file__).resolve().parents[1] / "src"
    with tempfile.TemporaryDirectory() as tmp, sync_playwright() as playwright:
        film = Path(tmp) / "初夏.2026.1080p.mkv"
        film.write_bytes(b"abc")
        film.with_suffix(".chs.srt").write_text("1")
        exe = Path(tmp) / "foyer"
        subprocess.run(["go", "build", "-buildvcs=false", "-o", exe, "."], cwd=src, check=True)
        env = {**os.environ, "XDG_CONFIG_HOME": tmp, "XDG_CACHE_HOME": tmp}
        server = subprocess.Popen([exe], env=env, stdout=subprocess.PIPE, text=True)
        try:
            address = server.stdout.readline().strip()
            assert address.startswith("http://127.0.0.1:")
            browser = playwright.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH") or None)
            page = browser.new_page(viewport={"width": 1380, "height": 900})
            errors = []
            page.on("pageerror", lambda error: errors.append(str(error)))
            page.set_default_timeout(10000)
            page.goto(address)
            page.wait_for_selector(".item")

            def press(text):
                page.get_by_text(text, exact=True).first.click()

            press("▶　播放")
            page.wait_for_selector("#player")
            press("✕")
            press("＋ 添加影片")
            page.fill("#src", str(film))
            press("加入片库")
            page.wait_for_selector('h1:has-text("初夏")')
            press("版本与字幕")
            page.wait_for_function("document.getElementById('sub')?.options.length === 3")
            page.select_option("#sub", index=2)
            press("只保存")
            page.wait_for_selector("#modal", state="hidden")
            press("＋ 想看")
            page.wait_for_selector('button:has-text("✓ 想看")')
            press("想看")
            page.reload()
            page.wait_for_selector('h1:has-text("初夏")')
            press("影评")
            page.wait_for_selector('a:has-text("豆瓣")')
            press("✕")
            press("偏好设置")
            page.select_option("#lang", "dual")
            press("保存")
            page.wait_for_selector("#modal", state="hidden")
            press("放映厅")
            page.fill("#q", "General")
            assert page.locator(".item").count() == 1
            assert page.locator("#elsewhere a").count() == 4
            page.locator(".item").first.click()
            press("影评")
            page.wait_for_selector('a:has-text("豆瓣")')
            press("✕")
            page.set_viewport_size({"width": 430, "height": 800})
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            assert not errors, errors
            browser.close()
        finally:
            server.terminate()
            server.wait(timeout=10)


if __name__ == "__main__":
    main()
