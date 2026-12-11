from django import template

register = template.Library()


@register.filter
def documents(materials):
    return [m for m in materials or [] if not (m.get("inline") or m.get("image_file"))]
