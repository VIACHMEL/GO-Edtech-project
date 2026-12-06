from django.test import SimpleTestCase

from crm_dashboard import categories_for, chart_for
from crm_forms import EntryForm


class ExpenseCategoriesTests(SimpleTestCase):
    def test_retired_categories_are_combined_without_losing_historical_amounts(self):
        categories = categories_for({
            "expense_minor": 3600,
            "expense_categories": [
                {"name": "Сервисы", "amount": 1100},
                {"name": "Транспорт", "amount": 900},
                {"name": "Материалы", "amount": 700},
                {"name": "Реклама", "amount": 600},
                {"name": "Прочие", "amount": 300},
            ],
        })
        chart = chart_for("expenses", [{
            "from": "2026-12-01", "to": "2026-12-07", "income": 0, "expense": 3600,
            "categories": {"Сервисы": 1100, "Транспорт": 900, "Материалы": 700, "Реклама": 600, "Прочие": 300},
        }], False, categories)

        expected = {"Прочие": 1900, "Сервисы": 1100, "Реклама": 600}
        self.assertEqual({item["name"]: item["amount"] for item in categories}, expected)
        self.assertEqual({bar["label"]: bar["value"] for bar in chart["groups"][0]["bars"]}, expected)

    def test_retired_category_can_stay_on_an_existing_expense_only(self):
        fields = {"category": "Материалы", "amount": "10", "occurred_on": "2026-12-01"}
        new = EntryForm("expense", [], False, fields, initial={"category": "Материалы"})
        self.assertIn("category", new.errors)

        existing = EntryForm("expense", [], True, {**fields, "revision": 1}, initial={"category": "Материалы"})
        self.assertTrue(existing.is_valid(), existing.errors)
