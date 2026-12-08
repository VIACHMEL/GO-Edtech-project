import json
from django import forms

from card_constants import PALETTES, FONTS


class CardForm(forms.Form):
    palette = forms.ChoiceField(label="Палитра", choices=PALETTES)
    font = forms.ChoiceField(label="Шрифт", choices=FONTS)
    blocks_json = forms.CharField(widget=forms.HiddenInput(), required=False)
    revision = forms.IntegerField(widget=forms.HiddenInput())

    def clean_blocks_json(self):
        raw = self.cleaned_data.get("blocks_json") or "[]"
        try:
            blocks = json.loads(raw)
        except json.JSONDecodeError:
            raise forms.ValidationError("Не удалось разобрать блоки")
        if not isinstance(blocks, list):
            raise forms.ValidationError("Блоки должны быть списком")
        return blocks

    def payload(self):
        return {
            "expected_revision": self.cleaned_data["revision"],
            "theme": {
                "palette": self.cleaned_data["palette"],
                "font": self.cleaned_data["font"],
            },
            "blocks": self.cleaned_data["blocks_json"],
        }