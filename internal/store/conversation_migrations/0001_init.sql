-- AUTOINCREMENT: el número de una conversación no se reutiliza.
CREATE TABLE conversations (
    id INTEGER PRIMARY KEY AUTOINCREMENT
);

CREATE TABLE turns (
    id              INTEGER PRIMARY KEY,
    conversation_id INTEGER NOT NULL REFERENCES conversations(id),
    question        TEXT    NOT NULL,
    reply           TEXT    NOT NULL,
    passages        TEXT    NOT NULL,
    asked_at        INTEGER NOT NULL
);

CREATE INDEX turns_conversation ON turns(conversation_id);
