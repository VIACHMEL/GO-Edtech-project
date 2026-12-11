from html.parser import HTMLParser
from django.template.loader import render_to_string
from django.test import SimpleTestCase


class VariantParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_table = False
        self.dialogs = {}
        self.dialogs_in_table = []
        self.buttons = []
        self.links = []

    def handle_starttag(self, tag, attrs):
        values = dict(attrs)
        if tag == 'table':
            self.in_table = True
        if tag == 'dialog':
            self.dialogs[values.get('id')] = values.get('aria-labelledby')
            if self.in_table:
                self.dialogs_in_table.append(values.get('id'))
        if tag == 'button':
            self.buttons.append(values)
        if tag == 'a' and 'href' in values:
            self.links.append(values['href'])

    def handle_endtag(self, tag):
        if tag == 'table':
            self.in_table = False


class CatalogWorkspaceTests(SimpleTestCase):
    def test_variant_dialogs_have_their_own_layout_and_a_safe_exit(self):
        page = render_to_string('teacher_worksheets.html', {
            'worksheets': [{'id': 42, 'status': 'published', 'title': 'Логика'}],
        })
        doc = VariantParser()
        doc.feed(page)
        self.assertFalse(doc.dialogs_in_table)
        self.assertEqual(doc.dialogs['archive-42'], 'archive-title-42')
        self.assertEqual(doc.dialogs['delete-42'], 'delete-title-42')
        self.assertEqual(doc.dialogs['clone-42'], 'clone-title-42')
        self.assertEqual(sum(b.get('formmethod') == 'dialog' for b in doc.buttons), 4)

    def test_initial_bank_offers_direct_exam_filters_without_querying_catalog(self):
        page = render_to_string('teacher_bank.html', {})
        doc = VariantParser()
        doc.feed(page)
        self.assertIn('?exam_type=oge&subject=math', doc.links)
        self.assertIn('?exam_type=ege&subject=informatics', doc.links)
