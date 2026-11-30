<template>
  <v-chip
    size="small"
    :prepend-icon="
      props.value
        ? 'mdi-alert'
        : props.state == FichesanitaireState.UpToDate
          ? 'mdi-check'
          : undefined
    "
    :color="props.value ? 'orange' : 'green'"
  >
    <v-tooltip activator="parent" v-if="props.value">
      {{ props.value }}
    </v-tooltip>
    {{
      props.value
        ? "Signalé"
        : props.state == FichesanitaireState.UpToDate
          ? "Aucun"
          : ""
    }}
  </v-chip>
</template>

<script lang="ts" setup>
import { FichesanitaireState, type FicheSanitaireExt } from "../../logic/api";
import { Formatters } from "@/utils";

const props = defineProps<{
  state: FichesanitaireState;
  value: string;
}>();

function color(f: FicheSanitaireExt) {
  return Formatters.colorFichesanitaireState(f.State);
}
</script>
