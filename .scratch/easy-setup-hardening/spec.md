# Spec: Endurecer easy-setup — hallazgos de la retro

Status: ready-for-agent

Origen: la retro de `easy-setup` (`.scratch/easy-setup/spec.md`, sección `## Comments`, 2026-12-21). Cada ticket cita el número del hallazgo de la retro del que sale.

## Problem Statement

`easy-setup` funciona y está publicada (`v0.0.1-alpha`), pero la retro encontró dos fallos graves en la configuración desde la interfaz. Guardar el Proveedor escribe el YAML antes de aplicarlo, así que un fallo deja en disco una configuración con la que Sparck no arranca. Además, `/status` puede mostrar la clave dentro del error del Proveedor. A eso se suman fricción de arquitectura (validación repartida, orquestación en la fachada, la web duplicando el adaptador), documentación desalineada, un test intermitente y algunas historias cubiertas a medias.

## Solution

Tickets independientes, por gravedad. Los dos primeros (de gravedad alta) van primero. Los de arquitectura (03, 04) dependen del 01, porque el 01 decide dónde vive la validación. Las decisiones de proceso y de ADR (07, 08) son del usuario.

## Out of Scope

- Cambiar el flujo de Ariadna para que entienda el tracker local: se hace en el repo del plugin, no aquí.
- Configurar el modelo de chat (punto 2 del backlog).
