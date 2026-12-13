from unittest.mock import patch

from django.test import SimpleTestCase


class BankEntryTests(SimpleTestCase):
    teacher = {"id": 5, "role": "teacher", "name": "Преподаватель"}
    task = {
        "id": 42, "current_version_id": 51, "subject": "math", "exam_type": "oge",
        "task_number": 12, "task_type": "short_answer", "content_text": "Полный текст примера",
    }

    def setUp(self):
        self.client.cookies["go_session"] = "test-token"

    @patch("backend_client.get_json", return_value=teacher)
    def test_initial_bank_waits_for_filters_without_fetching_go_catalog(self, api):
        response = self.client.get("/teacher/bank/")
        self.assertContains(response, "Выберите экзамен и предмет")
        self.assertNotContains(response, "data-bank-task")
        api.assert_called_once_with("/api/v1/me", "test-token")

    @patch("backend_client.get_json", return_value=teacher)
    def test_sort_or_pagination_alone_cannot_open_an_unfiltered_catalog(self, api):
        response = self.client.get("/teacher/bank/?sort=id&before_id=42&limit=1",
                                   headers={"Accept": "application/json"})
        self.assertEqual(response.json(), {"tasks": [], "next_before_id": None})
        api.assert_called_once_with("/api/v1/me", "test-token")

    @patch("backend_client.get_json")
    def test_oge_math_clears_difficulty_filter_sort_and_result_badges(self, api):
        api.side_effect = [self.teacher, {"tasks": [self.task], "next_before_id": 42}]
        response = self.client.get(
            "/teacher/bank/?subject=math&exam_type=oge&difficulty=high&sort=difficulty_desc"
        )
        self.assertContains(response, "ID 42")
        self.assertNotContains(response, 'class="task-difficulty')
        self.assertContains(response, 'name="difficulty" disabled')
        self.assertNotContains(response, 'difficulty=high')
        self.assertNotContains(response, 'sort=difficulty_desc')
        api.assert_called_with(
            "/api/v1/teacher/tasks?view=catalog&subject=math&limit=20&exam_type=oge&sort=number",
            "test-token",
        )

    @patch("backend_client.get_json")
    def test_ege_informatics_keeps_difficulty_filter_and_sort(self, api):
        api.side_effect = [self.teacher, {"tasks": [], "next_before_id": None}]
        response = self.client.get(
            "/teacher/bank/?subject=informatics&exam_type=ege&difficulty=high&sort=difficulty_desc"
        )
        self.assertContains(response, 'name="difficulty"')
        self.assertNotContains(response, 'name="difficulty" disabled')
        api.assert_called_with(
            "/api/v1/teacher/tasks?view=catalog&subject=informatics&limit=20&exam_type=ege&difficulty=high&sort=difficulty_desc",
            "test-token",
        )

    @patch("backend_client.get_json")
    def test_subtypes_available_before_search_and_select_number(self, api):
        facets = {"subtype_options": [{"name": "Тарифы", "numbers": [1, 2, 5]}]}
        api.side_effect = [self.teacher, facets, self.teacher, {
            "tasks": [], "next_before_id": None, "subtypes": ["Тарифы"], "task_number": 1, **facets,
        }]
        response = self.client.get("/teacher/bank/?facets=oge-subtypes", headers={"Accept": "application/json"})
        self.assertEqual(response.json(), facets)
        response = self.client.get("/teacher/bank/?subject=math&exam_type=oge&subtype=Тарифы")
        self.assertContains(response, 'data-number="1"')
        self.assertContains(response, "Тарифы")

    @patch("backend_client.get_json")
    def test_related_informatics_uses_numbered_navigation_between_full_cards(self, api):
        task = {**self.task, "subject": "informatics", "exam_type": "ege", "task_number": 20,
                "related_block": {"common_text": "Общие правила", "tasks": [
                    {"id": 41, "task_number": 19}, {"id": 42, "task_number": 20}, {"id": 43, "task_number": 21},
                ]},
                "related_conditions": [{"id": 41, "task_number": 19, "content_text": "Условие первого соседа"},
                                       {"id": 43, "task_number": 21, "condition_html": "<p>Условие второго соседа</p>"}]}
        api.side_effect = [self.teacher, {"tasks": [task], "next_before_id": None}]
        response = self.client.get("/teacher/bank/?id=42")
        self.assertContains(response, 'aria-current="true">№ 20')
        self.assertContains(response, 'href="/teacher/bank/?id=41#task-41">№ 19')
        self.assertContains(response, 'href="/teacher/bank/?id=43#task-43">№ 21')
        self.assertContains(response, "Полный текст примера", count=1)
        self.assertNotContains(response, "Условие первого соседа")
        self.assertNotContains(response, 'href="/teacher/bank/?id=42"')

    @patch("backend_client.get_json")
    def test_untagged_number_keeps_tasks_and_explains_empty_facet(self, api):
        api.side_effect = [self.teacher, {
            "tasks": [self.task], "next_before_id": None,
            "subtype_options": [{"name": "1–5 · Дороги", "numbers": [1, 2, 3, 4, 5]}],
        }]
        response = self.client.get("/teacher/bank/?subject=math&exam_type=oge&task_number=12")
        self.assertContains(response, "Нет заданий с указанным подтипом")
        self.assertContains(response, "ID 42")

    @patch("backend_client.get_json")
    def test_literal_search_spans_catalog_without_subject_and_keeps_cursor(self, api):
        api.side_effect = [self.teacher, {"tasks":[self.task],"total":12,"next_before_id":42}]
        result = self.client.get("/teacher/bank/", {"q":"текст"})
        self.assertContains(result,"Найдено: 12")
        self.assertContains(result,"before_id=42")
        self.assertNotContains(result,"condition-preview.js")
        self.assertContains(result, "Полный текст примера", count=1)
        self.assertNotContains(result, "Условие и материалы")
        self.assertNotContains(result, "bank-reading")
        self.assertIn("q=",api.call_args.args[0])

    @patch("backend_client.get_json")
    def test_availability_is_authorized_and_distinguished_from_task_selection(self,api):
        data={"numbers":[{"subject":"math","exam_type":"oge","number":12,"count":3,"difficulty":"base"}]}
        api.side_effect=[self.teacher,data]
        response=self.client.get("/teacher/bank/?facets=availability",headers={"Accept":"application/json"})
        self.assertEqual(response.json(),data)
        self.assertEqual(api.call_args.args,("/api/v1/teacher/tasks?view=availability","test-token"))
