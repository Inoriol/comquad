#!/usr/bin/env python3
"""
Browser integration tests for cockpit-comquad plugin.

These tests run inside a container with:
- systemd as PID 1 (started by the Makefile target, not overridden)
- podman + comquad installed
- cockpit-ws running
- chromium-headless for browser automation

The cockpit login uses the dedicated `cqtest` user created by vm.install
(CKP-36: cockpit rejects an empty root password).

Usage:
    python3 test-comquad.py [test_name]
"""

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

# Navigation timeouts. The cockpit shell rebuilds itself on every driver.get,
# and the plugin page spawns the comquad CLI before rendering data, so the
# waits below are deliberately generous.
SHELL_TIMEOUT = 30
PLUGIN_TIMEOUT = 30
DATA_TIMEOUT = 20

try:
    from selenium import webdriver
    from selenium.webdriver.chrome.options import Options
    from selenium.webdriver.common.by import By
    from selenium.webdriver.common.keys import Keys
    from selenium.common.exceptions import TimeoutException
    from selenium.webdriver.support.ui import WebDriverWait
    from selenium.webdriver.support import expected_conditions as EC
    HAS_SELENIUM = True
except ImportError:
    HAS_SELENIUM = False


COMPOSE_YAML = """
services:
  web:
    image: docker.io/library/nginx:alpine
  db:
    image: docker.io/library/postgres:16-alpine
    environment:
      POSTGRES_PASSWORD: test
"""

TEST_USER = "cqtest"


def run_as_test_user(args, cwd, timeout=180):
    """Run a comquad command as the cockpit test user."""
    return subprocess.run(
        [
            "sudo", "-u", TEST_USER, "-H",
            "env",
            f"HOME=/home/{TEST_USER}",
            f"XDG_RUNTIME_DIR=/run/user/{_uid(TEST_USER)}",
        ] + args,
        cwd=cwd,
        capture_output=True,
        text=True,
        timeout=timeout,
    )


def _uid(user):
    out = subprocess.run(["id", "-u", user], capture_output=True, text=True)
    return out.stdout.strip()


class CockpitBrowserTest(unittest.TestCase):
    """Base class for cockpit-comquad browser tests."""

    @classmethod
    def setUpClass(cls):
        if not HAS_SELENIUM:
            raise unittest.SkipTest("selenium not installed")

        cls.project_dir = tempfile.mkdtemp(prefix="comquad-test-")
        cls.project_name = Path(cls.project_dir).name
        # The test user must be able to read the project directory.
        subprocess.run(["chmod", "755", cls.project_dir])
        subprocess.run(["chown", "-R", f"{TEST_USER}:{TEST_USER}", cls.project_dir])

        # Write compose.yaml
        compose_path = Path(cls.project_dir) / "compose.yaml"
        compose_path.write_text(COMPOSE_YAML)
        subprocess.run(["chown", f"{TEST_USER}:{TEST_USER}", compose_path])

        # Deploy with comquad as the test user (rootless)
        result = run_as_test_user(["comquad", "up", "--no-diff"], cwd=cls.project_dir)
        if result.returncode != 0:
            print(f"comquad up failed: {result.stderr}", file=sys.stderr)
            raise RuntimeError(f"Failed to deploy test project: {result.stderr}")

        # Set up browser
        chrome_options = Options()
        chrome_options.add_argument("--headless")
        chrome_options.add_argument("--no-sandbox")
        chrome_options.add_argument("--disable-dev-shm-usage")
        chrome_options.add_argument("--disable-gpu")
        # Fedora's chromium-headless binary (symlinked to /usr/bin in the
        # test image).
        chrome_options.binary_location = "/usr/bin/chromium-headless"

        try:
            cls.driver = webdriver.Chrome(options=chrome_options)
            cls.driver.set_window_size(1280, 1024)
        except Exception as e:
            raise unittest.SkipTest(f"Cannot start browser: {e}")

        # Login to cockpit (CKP-36: failures are never swallowed). Login is
        # occasionally flaky under headless chromium (the click can race the
        # page's JS), so verify success and retry.
        cls._login(cls.driver)

    @staticmethod
    def _login(driver):
        """Log in and verify the shell loaded; retry up to 3 times.

        Success criterion: the cockpit title becomes "<page> - <user>@<host>"
        (the login screen shows only the bare hostname).
        """
        last_err = None
        for attempt in range(3):
            driver.get("http://localhost:9090")
            try:
                WebDriverWait(driver, 5).until(
                    lambda d: "@" in (d.title or "")
                )
                return  # already logged in (session cookie still valid)
            except TimeoutException:
                pass
            try:
                WebDriverWait(driver, SHELL_TIMEOUT).until(
                    EC.presence_of_element_located((By.ID, "login-user-input"))
                )
                driver.find_element(By.ID, "login-user-input").send_keys(TEST_USER)
                password_input = driver.find_element(By.ID, "login-password-input")
                password_input.send_keys("cqtestpass")
                password_input.send_keys(Keys.RETURN)
                WebDriverWait(driver, SHELL_TIMEOUT).until(
                    lambda d: "@" in (d.title or "")
                )
                WebDriverWait(driver, SHELL_TIMEOUT).until(
                    EC.presence_of_element_located((By.ID, "main"))
                )
                return
            except TimeoutException as e:
                last_err = e
        raise RuntimeError(f"cockpit login failed after 3 attempts: {last_err}")

    @classmethod
    def tearDownClass(cls):
        if hasattr(cls, "driver"):
            cls.driver.quit()

        # Clean up comquad project
        run_as_test_user(["comquad", "down", "-y"], cwd=cls.project_dir, timeout=60)

        # Clean up temp dir
        import shutil
        shutil.rmtree(cls.project_dir, ignore_errors=True)

    def navigate_to_comquad(self):
        """Navigate to the Comquad Stacks page.

        Cockpit embeds plugin pages in an iframe, so all element lookups
        must run inside the plugin frame (the top document only contains
        the shell).
        """
        self.enter_plugin_frame()
        self.wait_for_text("Comquad Stacks", timeout=PLUGIN_TIMEOUT)

    def enter_plugin_frame(self):
        """Switch into the plugin's iframe, navigating to it if needed."""
        self.driver.switch_to.default_content()
        if not self.in_comquad_frame():
            self.driver.get("http://localhost:9090/comquad")
        frame = WebDriverWait(self.driver, SHELL_TIMEOUT).until(
            self.frame_with_source_containing("/comquad/")
        )
        self.driver.switch_to.frame(frame)

    @staticmethod
    def frame_with_source_containing(fragment):
        """Expected condition: a visible iframe whose src contains fragment."""
        def _find(driver):
            for frame in driver.find_elements(By.TAG_NAME, "iframe"):
                src = frame.get_attribute("src") or ""
                if fragment in src and frame.is_displayed():
                    return frame
            return None
        return _find

    def in_comquad_frame(self):
        """True when the current frame is the comquad plugin page."""
        return "/comquad/" in (self.driver.current_url or "")

    def wait_for_text(self, text, timeout=10):
        """Wait for text to appear on the page."""
        WebDriverWait(self.driver, timeout).until(
            EC.presence_of_element_located(
                (By.XPATH, f"//*[contains(text(), '{text}')]")
            )
        )

    def wait_for_element(self, selector, timeout=10):
        """Wait for an element to be present (CSS or XPath auto-detected)."""
        by = By.XPATH if selector.startswith("//") else By.CSS_SELECTOR
        return WebDriverWait(self.driver, timeout).until(
            EC.presence_of_element_located((by, selector))
        )

    def find_status_label(self, timeout=15):
        """Find a status label element for the deployed project (CKP-37).

        Asserts on elements, not on page_source substrings: 'up' used to
        match 'popup' and 'group' and always pass.
        """
        def label_with_status(driver):
            for el in driver.find_elements(By.CSS_SELECTOR, ".pf-v6-c-label, .pf-v5-c-label, [data-label='Status']"):
                text = el.text.strip().lower()
                if text in ("running", "healthy", "up", "stopped", "degraded", "unknown"):
                    return el
            return None

        return WebDriverWait(self.driver, timeout).until(label_with_status)


@unittest.skipUnless(HAS_SELENIUM, "selenium not installed")
class TestStackDashboard(CockpitBrowserTest):
    """Test the stack dashboard (projects list)."""

    def test_page_loads(self):
        """Test that the Comquad Stacks page loads."""
        self.navigate_to_comquad()
        self.wait_for_text("Comquad Stacks")

    def test_project_listed(self):
        """Test that deployed project appears in the list."""
        self.navigate_to_comquad()
        self.wait_for_text(self.project_name, timeout=DATA_TIMEOUT)

    def test_project_has_status(self):
        """Test that project shows a status badge element."""
        self.navigate_to_comquad()
        self.wait_for_text(self.project_name, timeout=DATA_TIMEOUT)
        label = self.find_status_label()
        self.assertIsNotNone(label, "No status label element found for project")

    def test_refresh_button(self):
        """Test that refresh button exists and is clickable."""
        self.navigate_to_comquad()
        refresh_btn = self.wait_for_element("button[aria-label='Refresh']")
        self.assertTrue(refresh_btn.is_displayed())
        refresh_btn.click()
        # The refresh button disables itself while a reload is in flight
        # and re-enables afterwards.
        WebDriverWait(self.driver, 10).until(
            lambda d: d.find_element(By.CSS_SELECTOR, "button[aria-label='Refresh']").is_enabled()
        )

    def test_deploy_button(self):
        """Test that Deploy Stack button exists."""
        self.navigate_to_comquad()
        self.wait_for_text("Deploy Stack")


@unittest.skipUnless(HAS_SELENIUM, "selenium not installed")
class TestProjectDetail(CockpitBrowserTest):
    """Test the project detail view."""

    def setUp(self):
        self.navigate_to_comquad()
        self.wait_for_text(self.project_name, timeout=DATA_TIMEOUT)
        # Click on the project to open detail view
        project_link = self.driver.find_element(
            By.XPATH, f"//*[contains(text(), '{self.project_name}')]"
        )
        project_link.click()
        self.wait_for_text("Services", timeout=DATA_TIMEOUT)

    def test_detail_view_loads(self):
        """Test that project detail view loads."""
        self.wait_for_text(self.project_name)

    def test_services_tab(self):
        """Test that Services tab shows services."""
        # PatternFly tab titles render text in a nested <span>, so match on
        # the button's string value, not its direct text nodes.
        services_tab = self.wait_for_element("//button[contains(., 'Services')]")
        services_tab.click()
        self.wait_for_text("web")
        self.wait_for_text("db")

    def test_containers_tab(self):
        """Test that Containers tab shows containers."""
        containers_tab = self.wait_for_element("//button[contains(., 'Containers')]")
        containers_tab.click()
        self.wait_for_text("web")

    def test_resources_tab(self):
        """Test that Resources tab shows resources."""
        resources_tab = self.wait_for_element("//button[contains(., 'Resources')]")
        resources_tab.click()
        self.wait_for_text("network")

    def test_action_buttons(self):
        """Test that action buttons are present."""
        self.wait_for_text("Update")
        self.wait_for_text("Stop")
        self.wait_for_text("Remove")

    def test_back_button(self):
        """Test that back button works."""
        back_btn = self.wait_for_element("button[aria-label='Back']")
        back_btn.click()
        self.wait_for_text("Comquad Stacks")


if __name__ == "__main__":
    # Run specific tests if provided as arguments (method or class names).
    if len(sys.argv) > 1:
        wanted = set(sys.argv[1:])
        suite = unittest.TestSuite()
        for test_class in [TestStackDashboard, TestProjectDetail]:
            if test_class.__name__ in wanted:
                suite.addTests(unittest.defaultTestLoader.loadTestsFromTestCase(test_class))
                continue
            for method_name in dir(test_class):
                if method_name.startswith("test_") and method_name in wanted:
                    suite.addTest(test_class(method_name))
        runner = unittest.TextTestRunner(verbosity=2)
        result = runner.run(suite)
        sys.exit(0 if result.wasSuccessful() else 1)
    else:
        unittest.main(verbosity=2)
