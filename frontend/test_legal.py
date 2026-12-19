from django.test import SimpleTestCase


class LegalPagesTests(SimpleTestCase):
    def test_public_documents(self):
        for path, heading in (("/privacy/", "Политика конфиденциальности"),
                              ("/terms/", "Пользовательское соглашение")):
            with self.subTest(path=path):
                response = self.client.get(path)
                self.assertContains(response, f"<h1>{heading}</h1>")
                self.assertContains(response, "mailto:")
                self.assertNotContains(response, "Проект от")
                self.assertEqual(self.client.post(path).status_code, 405)

    def test_public_links(self):
        for page in ("/", "/register/"):
            with self.subTest(page=page):
                response = self.client.get(page)
                for url in ("/privacy/", "/terms/"):
                    self.assertContains(response, f'href="{url}"')

    def test_google_disclosure(self):
        response = self.client.get("/privacy/")
        for item in ('id="google"', "calendar.events.owned", "Limited Use",
                     "https://myaccount.google.com/connections"):
            self.assertContains(response, item)
