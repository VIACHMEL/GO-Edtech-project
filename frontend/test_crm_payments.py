"""Check the real CRM routes with synthetic, teacher-scoped API responses."""
from copy import deepcopy
from unittest.mock import patch
from urllib.parse import urlsplit
from uuid import uuid4

from django.test import SimpleTestCase


class CRMPaymentTests(SimpleTestCase):
    def setUp(self):
        self.client.cookies["go_session"] = "test"
        self.client.cookies["edtech_tz"] = "Asia/Tokyo"
        self.students = [
            {"id": 7, "name": "Пакет", "billing": "package", "rate_minor": 140000, "lesson_minutes": 90,
             "package_lessons": 8, "last_lesson_on": "2026-02-02", "last_lesson_minutes": 45},
            {"id": 8, "name": "Разово", "billing": "hourly", "rate_minor": 150001, "lesson_minutes": 60,
             "last_lesson_on": "2026-02-03", "last_lesson_minutes": 90},
        ]
        for s in self.students:
            s.update(balance_minor=0, weekly_minutes=180, status="active", revision=1,
                     paid_minor=0, charged_minor=0, held_minutes=0, last_paid_on="")
        self.activity = [
            {**self.students[0], "balance": 1050000, "paid": 0, "charged": 0, "held": 0, "minutes": 0,
             "advance_minutes": 450, "next_planned": "", "planned_minor": 0},
            {**self.students[1], "balance": 0, "paid": 225002, "charged": 225002, "held": 1, "minutes": 90,
             "advance_minutes": 0, "next_planned": "", "planned_minor": 0},
        ]
        self.writes = []
        self.api = patch("backend_client.get_json", side_effect=self.respond).start()
        self.addCleanup(patch.stopall)

    def respond(self, url, token, method="GET", payload=None):
        path = urlsplit(url).path
        if method != "GET":
            self.writes.append((path, method, payload))
            return {}
        if path == "/api/v1/me":
            return {"id": 2, "role": "teacher", "name": "Тест"}
        if path.endswith("/crm/summary"):
            return {"income_minor": 225002, "net_minor": 225002, "expense_minor": 0, "monthly_goal_minor": 0,
                    "active_students": 2, "held_minutes": 90, "student_activity": deepcopy(self.activity)}
        if path.endswith("/crm/students"):
            return {"students": deepcopy(self.students)}
        if "/crm/students/" in path:
            return deepcopy(next(s for s in self.students if str(s["id"]) == path.rsplit("/", 1)[1]))
        if path.endswith("/crm/entries"):
            return {"entries": []}
        if path.endswith("/crm/entries/22"):
            return {"id": 22, "student_id": 8, "student_name": "Разово", "kind": "payment", "voided": False,
                    "occurred_on": "2026-01-21", "amount_minor": 12345, "fixed_charge": False,
                    "payment_method": "Наличные", "revision": 3}
        if path.endswith("/teacher/students"):
            return {"students": []}
        if path.endswith("/teacher/lessons"):
            return []
        raise AssertionError(path)

    def new(self, student):
        return f"/teacher/crm/?tab=payments&new=payment&student={student}&month=2026-02"

    def test_prepaid_and_hourly_defaults_are_editable_and_not_ledger_entries(self):
        for student, expected_date, expected_amount in [(7, "2026-02-02", "16800"), (8, "2026-02-03", "2250.02")]:
            with self.subTest(student=student):
                response = self.client.get(self.new(student))
                self.assertEqual(response.status_code, 200)
                form = response.context["entry_form"]
                self.assertEqual(str(form["occurred_on"].value()), expected_date)
                self.assertEqual(str(form["amount"].value()), expected_amount)
                self.assertFalse(form["amount"].field.disabled)
                self.assertFalse(form["occurred_on"].field.disabled)
        self.assertFalse(self.writes)

    def test_balance_is_an_estimate_at_current_terms_even_without_new_payments(self):
        response = self.client.get("/teacher/crm/?tab=students&month=2026-02")
        self.assertContains(response, "5 полных занятий")
        self.assertContains(response, "7 ч 30 мин")
        self.assertContains(response, "Нет предоплаты")
        self.assertContains(response, "За каждое занятие")
        self.assertContains(response, "По текущей ставке")
        self.assertNotContains(response, "Оплаты за период")

    def test_period_flows_and_signed_balances_are_distinct(self):
        self.activity[0].update(paid=200000, charged=350000, balance=1050000)
        self.activity[1].update(paid=20000, charged=100000, balance=-90000)
        response = self.client.get("/teacher/crm/?tab=payments&month=2026-02")
        positive, negative = response.context["payment_rows"]
        self.assertEqual((positive["opening_display"], positive["closing_display"]), ("12\xa0000\xa0₽", "10\xa0500\xa0₽"))
        self.assertEqual((negative["opening_label"], negative["closing_label"]), ("К оплате", "К оплате"))
        self.assertEqual((negative["opening_display"], negative["closing_display"]), ("−100\xa0₽", "−900\xa0₽"))
        self.assertContains(response, "Баланс на начало")
        self.assertContains(response, "Баланс на конец")
        self.assertNotContains(response, "5 полных занятий")
        self.assertNotIn("kind=", positive["journal_url"])
        self.assertIn("student=7", positive["journal_url"])
        self.assertIn("start=2026-02-01", positive["journal_url"])
        self.assertFalse(self.writes)

    def test_carry_with_no_new_entries_is_not_reported_as_a_receipt(self):
        response = self.client.get("/teacher/crm/?tab=payments&month=2026-02")
        carry, settled = response.context["payment_rows"]
        self.assertEqual(carry["opening_display"], carry["closing_display"])
        self.assertEqual(carry["paid_display"], "0\xa0₽")
        self.assertEqual(settled["closing_label"], "Без остатка")

    def test_student_quick_facts_do_not_substitute_zero_for_missing_activity_or_rate(self):
        self.activity.pop()
        self.students[1]["rate_minor"] = 0
        response = self.client.get("/teacher/crm/?tab=students&month=2026-02")
        self.assertContains(response, "Ставка не указана")
        self.assertContains(response, "Нет данных")
        self.assertFalse(response.context["students"][1]["has_activity"])

    def test_rounding_each_meeting_does_not_consume_a_minute_of_an_exact_package(self):
        self.activity[0].update(rate_minor=100003, lesson_minutes=45, balance=75002*8, advance_minutes=359)
        response = self.client.get("/teacher/crm/?tab=students&month=2026-02")
        self.assertContains(response, "8 полных занятий")
        self.assertContains(response, "6 ч")

    def test_latest_linked_journal_lesson_uses_teachers_date_and_actual_duration(self):
        self.students[1].update(last_school_start_at="2026-02-04T20:00:00Z", last_school_minutes=45)
        response = self.client.get(self.new(8))
        form = response.context["entry_form"]
        self.assertEqual(str(form["occurred_on"].value()), "2026-02-05")
        self.assertEqual(str(form["amount"].value()), "1125.01")

    def test_missing_terms_do_not_generate_money_or_mistake_weekly_minutes_for_one_lesson(self):
        self.students[1].update(lesson_minutes=None, last_lesson_minutes=None, last_lesson_on="")
        form = self.client.get(self.new(8)).context["entry_form"]
        self.assertIsNone(form["amount"].value())
        self.students[0]["rate_minor"] = 0
        form = self.client.get(self.new(7)).context["entry_form"]
        self.assertIsNone(form["amount"].value())

    def test_manual_overrides_and_existing_payment_survive_every_step(self):
        fields = {"student_id": 8, "amount": "1250.37", "occurred_on": "2026-02-01",
                  "payment_method": "Перевод", "request_id": str(uuid4())}
        bad = self.client.post(self.new(8), {**fields, "amount": "-2"})
        self.assertEqual(bad.status_code, 400)
        self.assertEqual(bad.context["entry_form"]["amount"].value(), "-2")
        self.assertFalse(self.writes)
        self.assertEqual(self.client.post(self.new(8), fields).status_code, 302)
        payload = self.writes[-1][2]
        self.assertEqual((payload["amount_minor"], payload["occurred_on"], payload["payment_method"]),
                         (125037, "2026-02-01", "Перевод"))
        self.assertNotIn("lesson_count", payload)
        self.assertNotIn("lesson_id", payload)
        response = self.client.get("/teacher/crm/?tab=payments&entry=22&month=2026-02")
        existing = response.context["entry_form"]
        self.assertEqual(str(existing["amount"].value()), "123.45")
        self.assertEqual(existing["occurred_on"].value(), "2026-01-21")
        self.assertEqual(existing["payment_method"].value(), "Наличные")
        self.assertNotContains(response, 'id="crm-payment-defaults"')

    def test_editable_card_terms_do_not_treat_weekly_load_as_duration(self):
        path = "/teacher/crm/?tab=students&card=7&month=2026-02"
        form = self.client.get(path).context["student_form"]
        self.assertEqual(form["lesson_minutes"].value(), 90)
        self.assertEqual(form["package_lessons"].value(), 8)
        response = self.client.post(path, {"name": "Пакет", "status": "active", "billing": "package",
                                          "rate": "1400.57", "weekly_minutes": 180, "lesson_minutes": 75,
                                          "package_lessons": 6, "revision": 1})
        self.assertEqual(response.status_code, 302)
        payload = self.writes[-1][2]
        self.assertEqual((payload["rate_minor"], payload["weekly_minutes"], payload["lesson_minutes"],
                          payload["package_lessons"]), (140057, 180, 75, 6))

    def test_edit_form_preserves_method_amount_and_revision_at_save(self):
        response = self.client.post("/teacher/crm/?tab=payments&entry=22&month=2026-02",
                                    {"occurred_on": "2026-01-21", "amount": "123.45",
                                     "payment_method": "Наличные", "revision": 3})
        self.assertEqual(response.status_code, 302)
        path, method, data = self.writes[-1]
        self.assertEqual((path, method, data["amount_minor"], data["revision"], data["student_id"]),
                         ("/api/v1/teacher/crm/entries/22", "PUT", 12345, 3, 8))
    def test_charts_precede_registers_and_rows_explain_what_is_owed(self):
        for tab in ("students", "payments"):
            html = self.client.get(f"/teacher/crm/?tab={tab}&month=2026-02").content.decode()
            self.assertLess(html.index('class="crm-panel crm-main-chart"'), html.index("crm-register-title"))
        self.activity[0].update(paid=200000, charged=350000, balance=-90000)
        response = self.client.get("/teacher/crm/?tab=payments&month=2026-02")
        self.assertContains(response, "Не оплачено")
        self.assertContains(response, "Из чего сложилась сумма")
        self.assertContains(response, "Ученик заплатил")
        self.assertContains(response, "Стоимость проведённых уроков")
        self.assertEqual(response.context["payment_rows"][0]["closing_amount"], "900\xa0₽")
        response = self.client.get("/teacher/crm/?tab=students&month=2026-02")
        self.assertContains(response, "Не оплачено")
        self.assertContains(response, "Пакет на 8")

    def test_editors_keep_form_fields_and_do_not_mix_in_the_register(self):
        for url, name in [(self.new(7), "entry_form"),
                          ("/teacher/crm/?tab=students&card=7&month=2026-02", "student_form")]:
            with self.subTest(name=name):
                response = self.client.get(url)
                for field in response.context[name]:
                    self.assertContains(response, f'name="{field.html_name}"', count=1)
                self.assertNotContains(response, 'class="crm-panel crm-main-chart"')
                self.assertNotContains(response, 'id="crm-ledger"')
        self.assertFalse(self.writes)
