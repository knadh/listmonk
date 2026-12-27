{% set api = load_data(path="static/docs/swagger/collections.yaml", format="yaml") %}
{% set server = api.servers[0].url %}
{% set base = "/" ~ (server | split(pat="/") | last) %}
{% set endpoints = [] %}
{% for path, methods in api.paths %}
  {% for method, op in methods %}
    {% if tag in (op.tags | default(value=[])) %}
      {% set url = base ~ path %}
      {% if op.servers %}{% set url = path %}{% endif %}
      {% set anchor = method ~ "-" ~ (url | replace(from="/", to="") | replace(from="{", to="") | replace(from="}", to="")) %}
      {% set_global endpoints = [...endpoints, {
        "method": method | upper, "url": url, "path": path, "anchor": anchor, "op": op
      }] %}
    {% endif %}
  {% endfor %}
{% endfor %}

# API / {{ tag }}

{% for group in api.tags %}
{% if group.name == tag %}{{ group.description }}{% endif %}
{% endfor %}

| Method | Endpoint | Description |
| ------ | -------- | ----------- |
{% for e in endpoints -%}
| <span class="badge outline">{{ e.method }}</span> | [{{ e.url }}](#{{ e.anchor }}) | {{ e.op.summary }} |
{% endfor %}

{% for e in endpoints %}
{% set op = e.op %}
---

{% if op["x-alias"] %}<span id="{{ op["x-alias"] }}"></span>

{% endif %}## {{ e.method }} {{ e.url }} {{ "{#" ~ e.anchor ~ "}" }}

{{ op.description | default(value=op.summary) }}

{% for notice in op["x-notices"] | default(value=[]) %}
<div role="alert"{% if notice.type != "note" %} data-variant="{{ notice.type }}"{% endif %} class="flex-col gap-1 mb-4">
  <strong>{{ notice.title | default(value=notice.type | capitalize) }}</strong>

{{ notice.message }}

</div>
{% endfor %}

{% if op.requestBody %}
  {% for mime, content in op.requestBody.content %}
    {% if loop.first %}{% set_global request = content %}{% endif %}
  {% endfor %}
{% endif %}
{% include "api/parameters.md" %}

{{ op["x-docs"] | default(value="") }}

{% include "api/examples.md" %}

{{ op["x-docs-after"] | default(value="") }}
{% endfor %}
