SELECT format('ALTER DATABASE %I SET TimeZone TO %L', current_database(), 'UTC') \gexec
