from pathlib import Path

from django.test import SimpleTestCase


class AuditPreservedDecisionsTests(SimpleTestCase):
    def test_independent_task_illustrations_do_not_offer_an_enlargement_action(self):
        frontend = Path(__file__).resolve().parent
        for page in ("teacher_bank", "teacher_review", "student_result"):
            with self.subTest(page=page):
                template = (frontend / "templates" / f"{page}.html").read_text(encoding="utf-8")
                self.assertNotIn("condition_preview.html", template)
                self.assertNotIn("condition-preview.js", template)

    def test_canvas_can_still_be_magnified_independently_of_task_illustrations(self):
        editor = Path(__file__).resolve().parent / "solve-board" / "src" / "editor.jsx"
        self.assertIn('aria-label="Увеличить масштаб"', editor.read_text(encoding="utf-8"))
