-- À exécuter une fois en tant que postgres (psql -U postgres -f create-database.sql)
CREATE ROLE erp_app LOGIN PASSWORD 'CHANGER_MOI';
CREATE DATABASE textile_erp OWNER erp_app ENCODING 'UTF8' TEMPLATE template0;
\connect textile_erp
ALTER SCHEMA public OWNER TO erp_app;
