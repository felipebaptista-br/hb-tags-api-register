-- Alinha fields_schema ao formulário de ativação do client:
-- remove idioma / faixa etária / foto (type image); alergias opcionais; garante has_pacemaker.

UPDATE category
SET fields_schema = jsonb_set(
  fields_schema,
  '{fields}',
  COALESCE(
    (
      SELECT jsonb_agg(aligned.field ORDER BY aligned.ord)
      FROM (
        SELECT
          f.ord,
          CASE
            WHEN f.elem->>'key' = 'health.allergies' THEN
              jsonb_set(f.elem, '{required}', 'false'::jsonb)
            WHEN f.elem->>'key' = 'health.critical_alerts'
              AND NOT EXISTS (
                SELECT 1
                FROM jsonb_array_elements(COALESCE(f.elem->'options', '[]'::jsonb)) opt
                WHERE opt->>'value' = 'has_pacemaker'
              ) THEN
              jsonb_set(
                f.elem,
                '{options}',
                COALESCE(f.elem->'options', '[]'::jsonb) ||
                  '[{"value":"has_pacemaker","label":"Tem marca-passo"}]'::jsonb
              )
            ELSE f.elem
          END AS field
        FROM jsonb_array_elements(fields_schema->'fields') WITH ORDINALITY AS f(elem, ord)
        WHERE f.elem->>'key' NOT IN (
          'identity.language',
          'identity.age_range',
          'identity.photo_url'
        )
          AND COALESCE(f.elem->>'type', '') <> 'image'
      ) aligned
    ),
    '[]'::jsonb
  )
)
WHERE slug IN ('pet', 'elderly', 'neurodivergent')
  AND fields_schema IS NOT NULL
  AND jsonb_typeof(fields_schema->'fields') = 'array';
