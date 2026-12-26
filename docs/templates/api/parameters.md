{% if op.parameters or op.requestBody %}
### Parameters

{% set params = op.parameters | default(value=[]) %}
{% set schemas = [] %}
{% set requiredFields = [] %}
{% if op.requestBody %}
  {% set requiredFields = request.schema.required | default(value=[]) %}
  {% set schemas = request.schema.allOf | default(value=[request.schema]) %}
{% endif %}
{% include "api/table.md" %}

{# Multipart fields such as import params can contain a JSON string. #}
{% if op.requestBody and request.schema.properties %}
  {% for name, prop in request.schema.properties %}
    {% if prop["x-fields"] %}
### `{{ name }}` (JSON string)

{% set params = [] %}
{% set schemas = [prop["x-fields"]] %}
{% include "api/table.md" %}
    {% endif %}
  {% endfor %}
{% endif %}
{% endif %}
