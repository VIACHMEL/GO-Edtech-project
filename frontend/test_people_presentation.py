from types import SimpleNamespace
from django.test import SimpleTestCase
from django.template.loader import render_to_string


class PeoplePresentationTests(SimpleTestCase):
    def settings_page(self, section):
        return render_to_string("account_settings.html", {
            "base_template": "student_base.html", "section": section,
            "sections": {"profile": "Профиль", "security": "Безопасность"},
            "profile": {"name": "Анна", "email": "anna@example.invalid", "role": "student"},
            "account": {"username": "anna"}, "timezone_name": "Asia/Irkutsk", "timezone_fixed": "Asia/Irkutsk",
            "timezone_options": ["Asia/Irkutsk"],
        })

    def test_timezone_has_one_truth_and_is_below_account_identity(self):
        html = self.settings_page("profile")
        self.assertNotIn("Москва · UTC+3", html)
        self.assertIn("Asia/Irkutsk", html)
        self.assertLess(html.index('autocomplete="name"'), html.index('id="profile-zone"'))

    def test_password_has_its_own_sized_form(self):
        html = self.settings_page("security")
        self.assertIn("account-password", html)
        self.assertLess(html.index("Вход через Telegram"), html.index("Новый пароль"))
        self.assertIn("текущий пароль от Lentium", html)

    def test_student_detail_does_not_claim_limited_account_is_connected(self):
        html = render_to_string("teacher_student_detail.html", {
            "tab": "overview", "student": {"name": "Анна", "id": 7, "state": "blocked", "status_label": "Доступ ограничен"},
            "request": SimpleNamespace(GET={}, POST={}),
        })
        self.assertIn("Доступ ограничен", html)
        self.assertNotIn("Аккаунт подключён", html)
