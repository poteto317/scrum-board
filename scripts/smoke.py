#!/usr/bin/env python3
"""HTTP acceptance test against a running API and real MySQL; removes its own card."""
import json
import os
import time
import urllib.error
import urllib.request

BASE = os.environ.get('API_URL', 'http://127.0.0.1:8080')

def call(method, path, body=None, expected=200):
    data = None if body is None else json.dumps(body, ensure_ascii=False).encode()
    req = urllib.request.Request(BASE + path, data=data, method=method,
                                 headers={'Content-Type': 'application/json'})
    try:
        with urllib.request.urlopen(req, timeout=25) as res:
            status, raw = res.status, res.read()
    except urllib.error.HTTPError as exc:
        status, raw = exc.code, exc.read()
    assert status == expected, (method, path, status, raw.decode())
    return json.loads(raw) if raw else None

board = call('GET', '/api/board')
assert [c['name'] for c in board['columns'][:5]] == ['Todo', 'Doing', 'Review', 'Done', 'Close']
assert sum(c['title'] == 'ドラッグ＆ドロップでカードの移動・並べ替えを実装する'
           for c in board['items']) == 1
name = 'Smoke'
column = next((c for c in board['columns'] if c['name'] == name), None)
if column is None:
    column = call('POST', '/api/columns', {'name': name}, 201)
call('POST', '/api/columns', {'name': name}, 409)
card = call('POST', '/api/items', {'title': '  動作確認 🧪  ',
            'description': '実際のMySQLでCRUDを確認', 'columnId': 1}, 201)
path = f"/api/items/{card['id']}"
status_path = f"/api/items/by-number/{card['number']}/status"
assignee_path = f"/api/items/by-number/{card['number']}/assignee"
history_path = f"/api/items/by-number/{card['number']}/history"
try:
    assert isinstance(card['number'], int) and card['number'] > 0
    assert call('GET', f"/api/items/by-number/{card['number']}")['id'] == card['id']
    assert card['title'] == '動作確認 🧪'
    pr_url = 'https://github.com/poteto317/scrum-board/pull/2'
    pr_url2 = 'https://github.com/poteto317/scrum-board/pull/3'
    linked = call('PATCH', path, {'prUrls': ['  ' + pr_url + '  ', pr_url2]})
    assert linked['prUrls'] == [pr_url, pr_url2]
    assert next(c for c in call('GET', '/api/board')['items'] if c['id'] == card['id'])['prUrls'] == [pr_url, pr_url2]
    call('PATCH', path, {'prUrls': ['https://github.com.evil/a/b/pull/1'], 'title': 'must not change'}, 400)
    assert call('GET', path) == linked
    events = call('GET', history_path)['events']
    assert any(e['kind'] == 'created' for e in events)
    assert any(any(c['field'] == 'prUrls' and pr_url in c['after'] for c in e['changes']) for e in events)
    doing = next(c for c in board['columns'] if c['name'] == 'Doing')
    before_move = call('GET', path)
    refused = call('PATCH', status_path, {'status': 'Doing'}, 400)
    assert refused['code'] == 'assignee_required'
    assert call('PATCH', path, {'columnId': doing['id']}, 400)['code'] == 'assignee_required'
    assert call('GET', path) == before_move
    by_name = call('PATCH', status_path, {'status': 'Doing', 'assignee': 'claude'})
    assert by_name['assignee'] == 'Claude'
    assert by_name['id'] == card['id'] and by_name['columnId'] == doing['id']
    assert by_name['number'] == card['number'] and by_name['description'] == card['description']
    by_name = call('PATCH', status_path, {'status': column['name']})
    assert by_name['columnId'] == column['id']
    repeated = call('PATCH', status_path, {'status': column['name']})
    assert repeated['prUrls'] == [pr_url, pr_url2]
    assert repeated['number'] == card['number'] and repeated['columnId'] == column['id']
    history_before = call('GET', history_path)
    repeated = call('PATCH', status_path, {'status': column['name']})
    assert call('GET', history_path) == history_before
    call('PATCH', status_path, {'status': 'not-an-existing-status'}, 400)
    assert call('GET', path) == repeated
    assigned = call('PATCH', assignee_path, {'assignee': 'cursor'})
    assert assigned['assignee'] == 'Cursor' and assigned['id'] == card['id']
    assert assigned['number'] == card['number'] and assigned['prUrls'] == [pr_url, pr_url2]
    events = call('GET', history_path)['events']
    assert any(any(c['field'] == 'assignee' and c['after'] == 'Cursor' for c in e['changes']) for e in events)
    cleared = call('PATCH', assignee_path, {'assignee': ''})
    assert cleared['assignee'] == ''
    call('PATCH', assignee_path, {'assignee': 'x' * 61}, 400)
    call('PATCH', assignee_path, {'assignee': 'a\nb'}, 400)
    assert call('GET', path)['assignee'] == ''
    moved = call('PATCH', path, {'columnId': column['id']})
    assert moved['title'] == card['title'] and moved['description'] == card['description']
    assert moved['columnId'] == column['id']
    assert moved['number'] == card['number']
    assert call('GET', path)['number'] == card['number']
    call('PATCH', path, {'columnId': 999999}, 400)
    assert call('GET', path)['columnId'] == column['id']
    call('PATCH', path, {'title': '　 '}, 400)
    call('PATCH', path, {'description': 'あ' * 10001}, 400)
    call('POST', '/api/items', {'columnId': 1, 'title': 'あ' * 201}, 400)
    call('POST', '/api/columns', {'name': ' '}, 400)
    unchanged = call('PATCH', path, {'columnId': column['id']})
    assert unchanged['columnId'] == column['id']
    assert call('PATCH', path, {'prUrls': []})['prUrls'] == []
    print('PASS: PR links save/preserve/clear/invalid input; real MySQL CRUD, Unicode, partial update, status, assignee, duplicates, validation')
finally:
    call('DELETE', path, expected=204)
call('GET', history_path, expected=404)
call('GET', path, expected=404)
call('PATCH', status_path, {'status': 'Done'}, expected=404)
call('PATCH', assignee_path, {'assignee': 'Cursor'}, expected=404)
call('GET', f"/api/items/by-number/{card['number']}", expected=404)
print('PASS: deletion and 404; sample appears exactly once')
