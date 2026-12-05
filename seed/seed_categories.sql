-- Seed das categorias do MVP (executar depois das migrations).
-- Slugs: adult, elderly, athlete (mesmo schema), child, neurodivergent, pet.
-- Tipos alinhados ao client: text, textarea, date, bool, enum, enum_multi, text_list, contacts, medications.

-- =============================================================================
-- Adultos / Idosos / Esportistas (schema idêntico)
-- =============================================================================

INSERT INTO category (slug, name, fields_schema) VALUES (
  'adult', 'Adultos',
  $json${
  "version": 1,
  "fields": [
    {
      "key": "identity.full_name",
      "label": "Nome completo",
      "type": "text",
      "required": true,
      "group": "identity",
      "visibility": "public",
      "maxLength": 120
    },
    {
      "key": "identity.display_name",
      "label": "Apelido",
      "type": "text",
      "required": true,
      "group": "identity",
      "visibility": "public",
      "maxLength": 60
    },
    {
      "key": "contacts",
      "label": "Contatos de emergência",
      "type": "contacts",
      "required": true,
      "group": "contacts",
      "visibility": "public",
      "minItems": 1
    },
    {
      "key": "identity.birth_date",
      "label": "Data de nascimento",
      "type": "date",
      "required": false,
      "group": "identity",
      "visibility": "private"
    },
    {
      "key": "identity.sex",
      "label": "Sexo",
      "type": "enum",
      "required": false,
      "group": "identity",
      "visibility": "public",
      "options": [
        {"value": "male", "label": "Masculino"},
        {"value": "female", "label": "Feminino"},
        {"value": "other", "label": "Outro"}
      ]
    },
    {
      "key": "health.blood_type",
      "label": "Tipo sanguíneo",
      "type": "enum",
      "required": false,
      "group": "health",
      "visibility": "public",
      "options": [
        {"value": "A+", "label": "A+"},
        {"value": "A-", "label": "A-"},
        {"value": "B+", "label": "B+"},
        {"value": "B-", "label": "B-"},
        {"value": "AB+", "label": "AB+"},
        {"value": "AB-", "label": "AB-"},
        {"value": "O+", "label": "O+"},
        {"value": "O-", "label": "O-"},
        {"value": "unknown", "label": "Não sei"}
      ]
    },
    {
      "key": "health.allergies",
      "label": "Alergias",
      "type": "text_list",
      "required": false,
      "group": "health",
      "visibility": "public"
    },
    {
      "key": "health.critical_alerts",
      "label": "Alertas críticos",
      "type": "enum_multi",
      "required": false,
      "group": "health",
      "visibility": "public",
      "options": [
        {"value": "uses_anticoagulant", "label": "Usa anticoagulante"},
        {"value": "uses_insulin", "label": "Usa insulina"},
        {"value": "has_pacemaker", "label": "Tem marca-passo"},
        {"value": "epilepsy", "label": "Epilepsia"}
      ]
    },
    {
      "key": "health.medications",
      "label": "Medicamentos em uso",
      "type": "medications",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.conditions",
      "label": "Condições de saúde",
      "type": "text_list",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.doctor",
      "label": "Médico ou serviço de referência",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.health_plan.provider",
      "label": "Plano de saúde (operadora)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "health.health_plan.card_number",
      "label": "Plano de saúde (carteirinha)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "instructions.note",
      "label": "Observações",
      "type": "textarea",
      "required": false,
      "group": "instructions",
      "visibility": "restricted",
      "maxLength": 280
    },
    {
      "key": "extra.may_get_disoriented",
      "label": "Pode se desorientar ou se perder",
      "type": "bool",
      "required": false,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.cognitive_diagnosis",
      "label": "Diagnóstico cognitivo",
      "type": "enum",
      "required": false,
      "group": "extra",
      "visibility": "restricted",
      "options": [
        {"value": "alzheimer", "label": "Alzheimer"},
        {"value": "dementia", "label": "Demência"},
        {"value": "other", "label": "Outro"}
      ]
    },
    {
      "key": "extra.mobility_aids",
      "label": "Apoios de mobilidade",
      "type": "enum_multi",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "wheelchair", "label": "Cadeira de rodas"},
        {"value": "walker", "label": "Andador"},
        {"value": "cane", "label": "Bengala"}
      ]
    },
    {
      "key": "extra.sensory_aids",
      "label": "Óculos, aparelho auditivo ou prótese",
      "type": "enum_multi",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "glasses", "label": "Óculos"},
        {"value": "hearing_aid", "label": "Aparelho auditivo"},
        {"value": "prosthesis", "label": "Prótese"}
      ],
      "hint": "Marca-passo fica em Alertas críticos"
    },
    {
      "key": "extra.home_address",
      "label": "Endereço completo",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "private"
    }
  ]
}$json$::jsonb
)
ON CONFLICT (slug) DO UPDATE
  SET name = EXCLUDED.name, fields_schema = EXCLUDED.fields_schema, active = true;

INSERT INTO category (slug, name, fields_schema)
SELECT 'elderly', 'Idosos', fields_schema FROM category WHERE slug = 'adult'
ON CONFLICT (slug) DO UPDATE
  SET name = EXCLUDED.name, fields_schema = EXCLUDED.fields_schema, active = true;

INSERT INTO category (slug, name, fields_schema)
SELECT 'athlete', 'Esportistas', fields_schema FROM category WHERE slug = 'adult'
ON CONFLICT (slug) DO UPDATE
  SET name = EXCLUDED.name, fields_schema = EXCLUDED.fields_schema, active = true;

-- =============================================================================
-- Crianças
-- =============================================================================

INSERT INTO category (slug, name, fields_schema) VALUES (
  'child', 'Crianças',
  $json${
  "version": 1,
  "fields": [
    {
      "key": "identity.full_name",
      "label": "Nome completo",
      "type": "text",
      "required": true,
      "group": "identity",
      "visibility": "public",
      "maxLength": 120
    },
    {
      "key": "extra.guardians",
      "label": "Nomes dos responsáveis",
      "type": "text_list",
      "required": true,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "contacts",
      "label": "Contatos de emergência",
      "type": "contacts",
      "required": true,
      "group": "contacts",
      "visibility": "public",
      "minItems": 1
    },
    {
      "key": "identity.birth_date",
      "label": "Data de nascimento",
      "type": "date",
      "required": false,
      "group": "identity",
      "visibility": "private"
    },
    {
      "key": "identity.sex",
      "label": "Sexo",
      "type": "enum",
      "required": false,
      "group": "identity",
      "visibility": "public",
      "options": [
        {"value": "male", "label": "Masculino"},
        {"value": "female", "label": "Feminino"},
        {"value": "other", "label": "Outro"}
      ]
    },
    {
      "key": "health.blood_type",
      "label": "Tipo sanguíneo",
      "type": "enum",
      "required": false,
      "group": "health",
      "visibility": "public",
      "options": [
        {"value": "A+", "label": "A+"},
        {"value": "A-", "label": "A-"},
        {"value": "B+", "label": "B+"},
        {"value": "B-", "label": "B-"},
        {"value": "AB+", "label": "AB+"},
        {"value": "AB-", "label": "AB-"},
        {"value": "O+", "label": "O+"},
        {"value": "O-", "label": "O-"},
        {"value": "unknown", "label": "Não sei"}
      ]
    },
    {
      "key": "health.allergies",
      "label": "Alergias",
      "type": "text_list",
      "required": false,
      "group": "health",
      "visibility": "public"
    },
    {
      "key": "health.critical_alerts",
      "label": "Alertas críticos",
      "type": "enum_multi",
      "required": false,
      "group": "health",
      "visibility": "public",
      "options": [
        {"value": "uses_anticoagulant", "label": "Usa anticoagulante"},
        {"value": "uses_insulin", "label": "Usa insulina"},
        {"value": "epilepsy", "label": "Epilepsia"}
      ]
    },
    {
      "key": "health.medications",
      "label": "Medicamentos em uso",
      "type": "medications",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.conditions",
      "label": "Condições de saúde",
      "type": "text_list",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.doctor",
      "label": "Médico ou serviço de referência",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.health_plan.provider",
      "label": "Plano de saúde (operadora)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "health.health_plan.card_number",
      "label": "Plano de saúde (carteirinha)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "instructions.note",
      "label": "Observações",
      "type": "textarea",
      "required": false,
      "group": "instructions",
      "visibility": "restricted",
      "maxLength": 280
    },
    {
      "key": "extra.may_get_disoriented",
      "label": "Pode se desorientar ou se perder",
      "type": "bool",
      "required": false,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.sensory_aids",
      "label": "Óculos, aparelho auditivo ou prótese",
      "type": "enum_multi",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "glasses", "label": "Óculos"},
        {"value": "hearing_aid", "label": "Aparelho auditivo"},
        {"value": "prosthesis", "label": "Prótese"}
      ]
    },
    {
      "key": "extra.communication_tips",
      "label": "Como se comunicar",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "restricted",
      "maxLength": 140
    },
    {
      "key": "extra.home_address",
      "label": "Endereço completo",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "private"
    }
  ]
}$json$::jsonb
)
ON CONFLICT (slug) DO UPDATE
  SET name = EXCLUDED.name, fields_schema = EXCLUDED.fields_schema, active = true;

-- =============================================================================
-- Neurodivergentes
-- =============================================================================

INSERT INTO category (slug, name, fields_schema) VALUES (
  'neurodivergent', 'Neurodivergentes',
  $json${
  "version": 1,
  "fields": [
    {
      "key": "identity.full_name",
      "label": "Nome completo",
      "type": "text",
      "required": true,
      "group": "identity",
      "visibility": "public",
      "maxLength": 120
    },
    {
      "key": "extra.guardians",
      "label": "Nomes dos responsáveis",
      "type": "text_list",
      "required": true,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.syndromes",
      "label": "Síndrome",
      "type": "enum_multi",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "asd", "label": "TEA"},
        {"value": "adhd", "label": "TDAH"},
        {"value": "dyslexia_dyscalculia_dyspraxia", "label": "Dislexia, Discalculia, Dispraxia"},
        {"value": "tourette", "label": "Síndrome de Tourette"},
        {"value": "pwd", "label": "PCD"}
      ]
    },
    {
      "key": "contacts",
      "label": "Contatos de emergência",
      "type": "contacts",
      "required": true,
      "group": "contacts",
      "visibility": "public",
      "minItems": 1
    },
    {
      "key": "extra.communication_mode",
      "label": "Forma de comunicação",
      "type": "enum",
      "required": true,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "verbal", "label": "Verbal"},
        {"value": "partial", "label": "Verbal parcial"},
        {"value": "non_verbal", "label": "Não verbal"},
        {"value": "uses_aids", "label": "Usa pranchas ou gestos"}
      ]
    },
    {
      "key": "extra.sensory_triggers",
      "label": "Gatilhos sensoriais",
      "type": "enum_multi",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "light", "label": "Luz"},
        {"value": "noise", "label": "Sons"},
        {"value": "touch", "label": "Toque"},
        {"value": "crowd", "label": "Multidão"}
      ]
    },
    {
      "key": "extra.crisis_signs",
      "label": "Sinais de crise",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "restricted",
      "maxLength": 140
    },
    {
      "key": "instructions.what_helps",
      "label": "O que ajuda a acalmar",
      "type": "text",
      "required": false,
      "group": "instructions",
      "visibility": "public",
      "maxLength": 140
    },
    {
      "key": "identity.birth_date",
      "label": "Data de nascimento",
      "type": "date",
      "required": false,
      "group": "identity",
      "visibility": "private"
    },
    {
      "key": "identity.sex",
      "label": "Sexo",
      "type": "enum",
      "required": false,
      "group": "identity",
      "visibility": "public",
      "options": [
        {"value": "male", "label": "Masculino"},
        {"value": "female", "label": "Feminino"},
        {"value": "other", "label": "Outro"}
      ]
    },
    {
      "key": "health.blood_type",
      "label": "Tipo sanguíneo",
      "type": "enum",
      "required": false,
      "group": "health",
      "visibility": "public",
      "options": [
        {"value": "A+", "label": "A+"},
        {"value": "A-", "label": "A-"},
        {"value": "B+", "label": "B+"},
        {"value": "B-", "label": "B-"},
        {"value": "AB+", "label": "AB+"},
        {"value": "AB-", "label": "AB-"},
        {"value": "O+", "label": "O+"},
        {"value": "O-", "label": "O-"},
        {"value": "unknown", "label": "Não sei"}
      ]
    },
    {
      "key": "health.allergies",
      "label": "Alergias",
      "type": "text_list",
      "required": false,
      "group": "health",
      "visibility": "public"
    },
    {
      "key": "health.critical_alerts",
      "label": "Alertas críticos",
      "type": "enum_multi",
      "required": false,
      "group": "health",
      "visibility": "public",
      "options": [
        {"value": "uses_anticoagulant", "label": "Usa anticoagulante"},
        {"value": "uses_insulin", "label": "Usa insulina"},
        {"value": "has_pacemaker", "label": "Tem marca-passo"},
        {"value": "epilepsy", "label": "Epilepsia"}
      ]
    },
    {
      "key": "health.medications",
      "label": "Medicamentos em uso",
      "type": "medications",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.conditions",
      "label": "Condições de saúde",
      "type": "text_list",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.doctor",
      "label": "Médico ou serviço de referência",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.health_plan.provider",
      "label": "Plano de saúde (operadora)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "health.health_plan.card_number",
      "label": "Plano de saúde (carteirinha)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "instructions.note",
      "label": "Observações",
      "type": "textarea",
      "required": false,
      "group": "instructions",
      "visibility": "restricted",
      "maxLength": 280
    },
    {
      "key": "extra.may_get_disoriented",
      "label": "Pode se desorientar ou se perder",
      "type": "bool",
      "required": false,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.sensory_aids",
      "label": "Óculos, aparelho auditivo ou prótese",
      "type": "enum_multi",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "glasses", "label": "Óculos"},
        {"value": "hearing_aid", "label": "Aparelho auditivo"},
        {"value": "prosthesis", "label": "Prótese"}
      ],
      "hint": "Marca-passo fica em Alertas críticos"
    },
    {
      "key": "extra.home_address",
      "label": "Endereço completo",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "private"
    }
  ]
}$json$::jsonb
)
ON CONFLICT (slug) DO UPDATE
  SET name = EXCLUDED.name, fields_schema = EXCLUDED.fields_schema, active = true;

-- =============================================================================
-- PET
-- =============================================================================

INSERT INTO category (slug, name, fields_schema) VALUES (
  'pet', 'Pets',
  $json${
  "version": 1,
  "fields": [
    {
      "key": "identity.display_name",
      "label": "Nome do pet",
      "type": "text",
      "required": true,
      "group": "identity",
      "visibility": "public",
      "maxLength": 40
    },
    {
      "key": "extra.tutor_name",
      "label": "Nome do tutor",
      "type": "text",
      "required": true,
      "group": "extra",
      "visibility": "public",
      "maxLength": 120
    },
    {
      "key": "extra.tutor_phone",
      "label": "Contato do tutor",
      "type": "text",
      "required": true,
      "group": "extra",
      "visibility": "public",
      "hint": "Telefone ou WhatsApp com DDI"
    },
    {
      "key": "contacts",
      "label": "Outros contatos",
      "type": "contacts",
      "required": false,
      "group": "contacts",
      "visibility": "public"
    },
    {
      "key": "extra.species",
      "label": "Espécie",
      "type": "enum",
      "required": true,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "dog", "label": "Cachorro"},
        {"value": "cat", "label": "Gato"},
        {"value": "other", "label": "Outro"}
      ]
    },
    {
      "key": "extra.breed",
      "label": "Raça",
      "type": "text",
      "required": true,
      "group": "extra",
      "visibility": "public",
      "hint": "Aceita \"sem raça definida\""
    },
    {
      "key": "extra.sex",
      "label": "Sexo",
      "type": "enum",
      "required": true,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "male", "label": "Macho"},
        {"value": "female", "label": "Fêmea"}
      ]
    },
    {
      "key": "extra.neutered",
      "label": "Castrado",
      "type": "bool",
      "required": true,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.coat_color",
      "label": "Cor, pelagem e sinais particulares",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.temperament",
      "label": "Temperamento",
      "type": "enum",
      "required": true,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "docile", "label": "Dócil"},
        {"value": "shy", "label": "Medroso"},
        {"value": "may_bite", "label": "Pode morder"}
      ]
    },
    {
      "key": "extra.birth_date",
      "label": "Data de nascimento",
      "type": "date",
      "required": false,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.size",
      "label": "Porte",
      "type": "enum",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "options": [
        {"value": "small", "label": "Pequeno"},
        {"value": "medium", "label": "Médio"},
        {"value": "large", "label": "Grande"}
      ]
    },
    {
      "key": "extra.weight_kg",
      "label": "Peso (kg)",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "public"
    },
    {
      "key": "extra.microchip",
      "label": "Número do microchip",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "restricted"
    },
    {
      "key": "extra.rabies_vaccine",
      "label": "Data vacina antirrábica",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "hint": "Mês/ano (MM/AAAA)",
      "maxLength": 7
    },
    {
      "key": "extra.other_vaccines",
      "label": "Outras vacinas",
      "type": "medications",
      "required": false,
      "group": "extra",
      "visibility": "public",
      "hint": "Tipo da vacina e mês/ano (MM/AAAA) no campo dose"
    },
    {
      "key": "health.allergies",
      "label": "Alergias",
      "type": "text_list",
      "required": false,
      "group": "health",
      "visibility": "public"
    },
    {
      "key": "health.critical_alerts",
      "label": "Alertas críticos",
      "type": "enum_multi",
      "required": false,
      "group": "health",
      "visibility": "public",
      "options": [
        {"value": "diabetes", "label": "Diabetes"},
        {"value": "epilepsy", "label": "Epilepsia"},
        {"value": "heart_condition", "label": "Problema cardíaco"}
      ]
    },
    {
      "key": "health.medications",
      "label": "Medicação contínua",
      "type": "medications",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.vet",
      "label": "Veterinário de referência",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "restricted"
    },
    {
      "key": "health.health_plan.provider",
      "label": "Plano de saúde (operadora)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "health.health_plan.card_number",
      "label": "Plano de saúde (carteirinha)",
      "type": "text",
      "required": false,
      "group": "health",
      "visibility": "private"
    },
    {
      "key": "extra.tutor_address",
      "label": "Endereço do tutor",
      "type": "text",
      "required": false,
      "group": "extra",
      "visibility": "private"
    }
  ]
}$json$::jsonb
)
ON CONFLICT (slug) DO UPDATE
  SET name = EXCLUDED.name, fields_schema = EXCLUDED.fields_schema, active = true;
