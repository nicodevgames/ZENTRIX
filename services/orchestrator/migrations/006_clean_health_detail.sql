-- Limpia mensajes de error antiguos que repetían los datos enviados (podían incluir parte de un token).
UPDATE ad_accounts SET health='unknown', health_detail='' WHERE health_detail LIKE '%input%' OR health_detail LIKE '%422%';
