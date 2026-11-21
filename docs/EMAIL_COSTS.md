# Custos do motor de e-mail

A API envia e-mails transacionais pelo [EmailJS](https://www.emailjs.com) (serviço Gmail): confirmação de cadastro e código de troca de senha. Um usuário típico gera cerca de **1 e-mail no cadastro** e, no máximo, **alguns** ao trocar senha. Volume mensal ≈ cadastros + trocas de senha.

Preços abaixo são públicos, em USD, e mudam. Confira o site do provedor antes de fechar contrato.

## EmailJS (escolhido)

| Faixa | Preço aproximado |
| --- | --- |
| Free | 200 e-mails/mês |
| Personal / Higher | planos pagos com cotas maiores |

Para MVP com poucos cadastros/dia o free costuma bastar. O envio sai pela conta Gmail conectada ao service (`service_x17vyt8`).

Template esperado: To Email = `{{email}}`, Subject = `{{subject}}`. Variáveis `name`, `email`, `subject`, `code` (6 dígitos) e `message`. O HTML para colar no painel está em [emailjs-template.html](emailjs-template.html). No backend, `EMAILJS_PRIVATE_KEY` é enviada como `accessToken`.

## Alternativas (se escalar)

| Provedor | Nota |
| --- | --- |
| Amazon SES | ~US$ 0,10 / 1.000 e-mails; mais barato em volume |
| Resend | Free ~3.000/mês; API HTTP simples |
| SendGrid | Free ~100/dia |

Se o volume passar do free do EmailJS com frequência, migrar a implementação `mailer.Mailer` sem mudar as rotas.
