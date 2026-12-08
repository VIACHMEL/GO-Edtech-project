"""Проверка ссылок и полноты снимка; не запускает сервер, БД или импорт.

Из корня: python docs/obsidian/backend/check_map.py
"""
from pathlib import Path
from urllib.parse import unquote
import hashlib
import json
import re

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def require(condition, message):
    if not condition:
        raise SystemExit('FAIL: ' + message)


def without_code(text):
    text = re.sub(r'^```[^\n]*\n.*?^```\s*$', '', text, flags=re.M | re.S)
    return re.sub(r'`[^`\n]*`', '', text)


snapshot = json.loads((HERE / 'source-manifest.json').read_text(encoding='utf-8'))
entries = snapshot['files']
production = {p.relative_to(ROOT).as_posix() for p in (ROOT / 'backend').rglob('*.go')
              if not p.name.endswith('_test.go')}
migrations = {p.relative_to(ROOT).as_posix() for p in (ROOT / 'backend/internal/db/migrations').glob('*.sql')}
require({entry['path'] for entry in entries} == production | migrations,
        'production/migration files differ from snapshot')
function_count = type_count = 0
registry = (HERE / 'Backend 13 — Исходники и функции.md').read_text(encoding='utf-8')
registry_sections = re.split(r'^## ', registry, flags=re.M)
for entry in entries:
    source = ROOT / entry['path']
    text = source.read_text(encoding='utf-8')
    digest = hashlib.sha256(source.read_bytes().replace(b'\r\n', b'\n')).hexdigest()
    require(digest == entry['sha256'], 'changed source: ' + entry['path'])
    require((HERE / entry['note']).is_file(), 'missing module note: ' + entry['note'])
    if source.suffix != '.go':
        continue
    names = []
    for match in re.finditer(r'^func (?:\(([^)]+)\) )?(\w+)(?:\[[^\]\n]+\])?\(', text, re.M):
        receiver = match[1].split()[-1] + '.' if match[1] else ''
        names.append((receiver + match[2], text.count('\n', 0, match.start()) + 1))
    require(names == [(fn['name'], fn['line']) for fn in entry['functions']],
            'function inventory differs: ' + entry['path'])
    types = re.findall(r'^type (\w+) ', text, re.M)
    require(types == entry['types'], 'type inventory differs: ' + entry['path'])
    section = next((s for s in registry_sections if s.startswith(entry['path'][8:] + '\n')), '')
    require(section, 'missing file in registry: ' + entry['path'])
    for name, line in names:
        require(f'`{name}` · строка {line} |' in section, 'missing function explanation: ' + name)
    function_count += len(names)
    type_count += len(types)

routes = json.loads((HERE / 'route-manifest.json').read_text(encoding='utf-8'))
def registered_routes(source):
    constants = dict(re.findall(r'^const (\w+) = "(/[^"\n]+)"$', source, re.M))
    for line in source.splitlines():
        # Registrations use HandleFunc, literal route lists or the CRM dispatch map.
        # Comparisons with r.Pattern inside handlers are not registrations.
        if line.lstrip().startswith('"') or 'mux.HandleFunc("' in line or 'range []string{' in line:
            yield from re.findall(r'"((?:GET|POST|PUT|PATCH|DELETE) /[^"\n]+)"', line)
            for method, name, suffix in re.findall(
                    r'"(GET|POST|PUT|PATCH|DELETE) "\s*\+\s*(\w+)(?:\s*\+\s*"(/[^"\n]*)")?', line):
                if name in constants:
                    yield f'{method} {constants[name]}{suffix}'

patterns = [(pattern, source) for source in sorted(production)
            for pattern in registered_routes((ROOT / source).read_text(encoding='utf-8'))]
require(len(set(patterns)) == len(patterns), 'duplicate route registration')
require(len({pattern for pattern, _ in patterns}) == len(patterns), 'route registered in multiple files')
require(set(patterns) == {(r['pattern'], r['source']) for r in routes}, 'route inventory differs')
api = (HERE / 'Backend 14 — Справочник API.md').read_text(encoding='utf-8')
for route in routes:
    require('`' + route['pattern'] + '`' in api, 'missing API explanation: ' + route['pattern'])

# Native wiki links resolve by unique filename inside docs/obsidian.
known = {}
for p in (ROOT / 'docs/obsidian').rglob('*'):
    if p.suffix in ('.md', '.canvas'):
        for key in (p.stem, p.name):
            known.setdefault(key, set()).add(p)
links = edges = cards = 0

def check_links(text, source):
    global links
    text = without_code(text)
    for target in re.findall(r'\[\[([^\]]+)\]\]', text):
        name = target.split('|')[0].split('#')[0]
        require(len(known.get(name, set())) == 1, f'broken/ambiguous wiki link in {source.name}: {name}')
        links += 1
    for raw in re.findall(r'(?<!!)\[[^\]\n]+\]\(([^)\n]+)\)', text):
        raw = raw.strip('<>')
        if re.match(r'[a-zA-Z]+:', raw):
            continue
        path = unquote(raw.split('#')[0])
        require((source.parent / path).exists(), f'broken source link in {source.name}: {raw}')
        links += 1

for p in HERE.glob('*.md'):
    text = p.read_text(encoding='utf-8')
    require(text.count('```') % 2 == 0, 'unclosed fenced block: ' + p.name)
    check_links(text, p)
for p in HERE.glob('*.canvas'):
    data = json.loads(p.read_text(encoding='utf-8'))
    ids = {n['id'] for n in data['nodes']}
    require(len(ids) == len(data['nodes']), 'duplicate canvas node: ' + p.name)
    nodes = [n for n in data['nodes'] if n['type'] == 'text']
    for node in nodes:
        require(node['width'] > 0 and node['height'] > 0, 'invalid card dimensions')
        check_links(node['text'], p)
    for index, a in enumerate(nodes):
        for b in nodes[index + 1:]:
            require(a['x'] + a['width'] <= b['x'] or b['x'] + b['width'] <= a['x']
                    or a['y'] + a['height'] <= b['y'] or b['y'] + b['height'] <= a['y'],
                    f'overlapping cards in {p.name}: {a["id"]}/{b["id"]}')
    for edge in data['edges']:
        require(edge['fromNode'] in ids and edge['toNode'] in ids, 'broken canvas edge')
        require(edge['fromSide'] in ('top', 'bottom', 'left', 'right')
                and edge['toSide'] in ('top', 'bottom', 'left', 'right'), 'invalid edge side')
    cards += len(nodes)
    edges += len(data['edges'])

print(f'PASS: {len(production)} production Go files, {function_count} functions, {type_count} types')
print(f'PASS: {len(migrations) // 2} migration pairs, {len(routes)} registered route patterns')
print(f'PASS: {links} resolved links, 3 Canvas files, {cards} cards, {edges} edges; no card overlaps')
print('Scope: snapshot and documentation integrity; no runtime/DB behavior is asserted')
