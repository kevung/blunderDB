<script>
    // La barre de lecture d'une Leçon (ADR-0066) : le texte de l'étape au-dessus du plateau,
    // l'étape précédente et la suivante. Ce que l'étape montre s'ouvre par les gestes existants.
    // « Étape faite » est le seul geste qui écrive quelque chose (ADR-0069).
    import { t } from '../i18n';
    import { lessonStore, lessonStepIndexStore, lessonStepStore, lessonDoneStore } from '../stores/lessonStore.js';
    import { nextStep, previousStep, closeLesson, toggleStepDone } from '../services/lessonService.js';
    import { openLessonEditor } from '../services/lessonService.js';
    import { libraryDrag } from '../utils/libraryDrag.js';
    import { activeGroupId } from '../stores/groupActivityStore.js';
    import ContextMenu from './ContextMenu.svelte';
    import { menuFor } from '../services/actionCatalog.js';
    import { sendContext } from '../services/sendActions.js';

    let total = $derived($lessonStore?.steps?.length ?? 0);
    let index = $derived($lessonStepIndexStore);
    let step = $derived($lessonStepStore);
    let doneCount = $derived(Object.keys($lessonDoneStore).length);
    let stepDone = $derived(step ? !!$lessonDoneStore[step.id] : false);

    /** @type {{ x: number, y: number, items: any[] } | null} */
    let menu = $state(null);

    /** @param {MouseEvent} event */
    function openMenu(event) {
        const lesson = $lessonStore;
        if (!lesson) return;
        event.preventDefault();
        const send = sendContext('lesson', lesson.id, lesson.name);
        menu = { x: event.clientX, y: event.clientY, items: menuFor('lesson', { ...send, do: { ...send.do, edit: () => openLessonEditor(lesson.id) } }, $t) };
    }
</script>

{#if $lessonStore && step}
    <div class="lesson-bar" role="region" aria-label={$t('lesson.title')}>
        <div class="head">
            <span
                class="name"
                data-testid="lesson-name"
                title={$t('transfer.dragLesson')}
                role="button"
                tabindex="0"
                oncontextmenu={openMenu}
                use:libraryDrag={() => ($lessonStore ? { group: $activeGroupId, kind: 'lesson', id: $lessonStore.id, label: $lessonStore.name } : null)}
            >
                {$lessonStore.name}
            </span>
            <span class="progress">{$t('lesson.progress', { i: index + 1, n: total })}</span>
            <span class="done-count">{$t('lesson.doneCount', { done: doneCount, n: total })}</span>
            {#if step.title}<span class="step-title">{step.title}</span>{/if}
            <span class="actions">
                <label class="done" title={$t('lesson.stepDoneHint')}>
                    <input type="checkbox" checked={stepDone} onchange={() => toggleStepDone(step.id)} />
                    {$t('lesson.stepDone')}
                </label>
                <button type="button" onclick={previousStep} disabled={index === 0}>{$t('lesson.previous')}</button>
                <button type="button" onclick={nextStep} disabled={index + 1 >= total}>{$t('lesson.next')}</button>
                <button type="button" onclick={() => openLessonEditor($lessonStore.id)}>{$t('lesson.edit')}</button>
                <button type="button" onclick={closeLesson}>{$t('lesson.close')}</button>
            </span>
        </div>
        {#if step.text}<p class="text">{step.text}</p>{/if}
    </div>
{/if}
{#if menu}
    <ContextMenu x={menu.x} y={menu.y} items={menu.items} onClose={() => (menu = null)} testid="lesson-menu" />
{/if}

<style>
    .lesson-bar {
        padding: 0.25em 0.6em;
        border-bottom: 1px solid var(--color-border);
        background: var(--color-surface-alt);
    }

    .head {
        display: flex;
        align-items: center;
        gap: 0.8em;
        flex-wrap: wrap;
    }

    .name,
    .progress {
        font-weight: 600;
    }

    .done-count {
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }

    .done {
        display: flex;
        align-items: center;
        gap: 0.25em;
        cursor: pointer;
    }

    .step-title {
        color: var(--color-text-muted);
    }

    .text {
        margin: 0.3em 0 0.1em;
        white-space: pre-wrap;
        max-height: 8em;
        overflow-y: auto;
    }

    .actions {
        margin-left: auto;
        display: flex;
        gap: 0.3em;
    }

    .actions button {
        cursor: pointer;
    }
</style>
