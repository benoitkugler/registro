<template>
  <v-card
    title="Import de virements"
    :subtitle="
      step === 'file'
        ? 'Sélectionner un relevé bancaire'
        : 'Vérifier et attribuer chaque virement'
    "
  >
    <template v-if="step === 'file'">
      <v-card-text>
        <!-- TODO: adapt hint when supporting Repere bank -->
        <v-file-input
          v-model="file"
          label="Relevé bancaire"
          accept=".xlsx"
          prepend-icon="mdi-file-excel"
          show-size
          hint="Relevé Crédit Mutuel au format Excel (.xlsx)"
          persistent-hint
        ></v-file-input>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn
          color="primary"
          :loading="loading"
          :disabled="!file"
          @click="importFile"
        >
          Analyser...
        </v-btn>
      </v-card-actions>
    </template>

    <template v-else>
      <v-card-text>
        <v-alert v-if="!rows.length" type="info">
          Aucun virement trouvé dans ce relevé.
        </v-alert>
        <v-table v-else density="compact">
          <thead>
            <tr>
              <th class="text-left">Date</th>
              <th class="text-left">Libellé</th>
              <th class="text-right">Montant</th>
              <th class="text-center">Importation</th>
              <th class="text-center">Rapprochement</th>
              <th class="text-left">Dossier à modifier</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="entry in rows" :key="entry.index">
              <td>
                {{
                  Formatters.date(entry.row.Transaction.Date, "short", false)
                }}
              </td>
              <td>
                <v-text-field
                  v-model="entry.label"
                  density="compact"
                  variant="outlined"
                  hide-details
                  :disabled="
                    entry.row.AlreadyMatched === AlreadyImported.UserImported
                  "
                  style="min-width: 16em"
                ></v-text-field>
              </td>
              <td class="text-right">
                {{ formatAmount(entry.row.Transaction) }}
              </td>
              <td class="text-center">
                <v-chip
                  size="small"
                  :color="importColors[entry.row.AlreadyMatched].color"
                  :prepend-icon="importColors[entry.row.AlreadyMatched].icon"
                >
                  {{ AlreadyImportedLabels[entry.row.AlreadyMatched] }}
                </v-chip>
              </td>
              <td class="text-center">
                <v-chip
                  size="small"
                  :color="matchTypeColors[entry.row.MatchType]"
                >
                  {{ VirementMatchTypeLabels[entry.row.MatchType] }}
                </v-chip>
              </td>

              <td style="min-width: 20em" class="py-1">
                <SelectDossier
                  v-model="entry.idDossier"
                  label=""
                  :suggestions="entry.row.Dossiers || []"
                  :readonly="
                    entry.row.AlreadyMatched === AlreadyImported.UserImported
                  "
                ></SelectDossier>
              </td>
              <td>
                <v-btn
                  size="small"
                  color="primary"
                  variant="tonal"
                  :loading="entry.loading"
                  :disabled="
                    entry.row.AlreadyMatched === AlreadyImported.UserImported ||
                    entry.idDossier === 0
                  "
                  @click="validate(entry)"
                >
                  {{
                    entry.row.AlreadyMatched === AlreadyImported.UserImported
                      ? "Importé"
                      : "Valider"
                  }}
                </v-btn>
              </td>
            </tr>
          </tbody>
        </v-table>
      </v-card-text>
      <v-card-actions>
        <v-btn variant="text" @click="step = 'file'">Retour</v-btn>
      </v-card-actions>
    </template>
  </v-card>
</template>

<script setup lang="ts">
import { ref } from "vue";
import {
  AlreadyImported,
  AlreadyImportedLabels,
  CurrencyLabels,
  VirementMatchType,
  VirementMatchTypeLabels,
  type AlreadyImported as AlreadyImportedType,
  type IdDossier,
  type Transaction,
  type VirementImportRow,
  type VirementImportValidatedIn,
  type VirementMatchType as VirementMatchTypeType,
} from "../../logic/api";
import { controller } from "../../logic/logic";
import { Formatters } from "@/utils";

type Entry = {
  index: number;
  row: VirementImportRow;
  idDossier: IdDossier;
  label: string;
  loading: boolean;
};

const emit = defineEmits<{
  (e: "validated", idDossier: IdDossier): void;
}>();

const step = ref<"file" | "rows">("file");
const file = ref<File | null>(null);
const loading = ref(false);
const rows = ref<Entry[]>([]);

const matchTypeColors: Record<VirementMatchTypeType, string> = {
  [VirementMatchType.VirementNotMatched]: "grey",
  [VirementMatchType.VirementMatchedByPersonName]: "blue",
  [VirementMatchType.VirementMatchedByIN]: "green",
};
const importColors: Record<
  AlreadyImportedType,
  { color: string; icon: string }
> = {
  [AlreadyImported.NotImported]: { color: "grey", icon: "" },
  [AlreadyImported.ProbablyImported]: {
    color: "orange",
    icon: "mdi-information",
  },
  [AlreadyImported.UserImported]: { color: "green", icon: "mdi-check" },
};

function formatAmount(transaction: Transaction) {
  return Formatters.montant({
    Cent: transaction.Montant,
    Currency: transaction.Currency,
  });
}

async function importFile() {
  if (!file.value) return;
  loading.value = true;
  const res = await controller.VirementsImport(file.value);
  loading.value = false;
  if (res == null) return;

  rows.value = res.map((row, index) => ({
    index,
    row,
    idDossier: row.Dossiers?.[0]?.Id ?? (0 as IdDossier),
    label: row.Transaction.Libelle,
    loading: false,
  }));
  step.value = "rows";
}

async function validate(entry: Entry) {
  if (
    entry.idDossier === 0 ||
    entry.row.AlreadyMatched === AlreadyImported.UserImported
  )
    return;
  entry.loading = true;
  const args: VirementImportValidatedIn = {
    IdDossier: entry.idDossier,
    Transaction: entry.row.Transaction,
    Match: entry.row.Match,
    Label: entry.label,
  };
  const res = await controller.VirementImportValidated(args);
  entry.loading = false;
  if (res == null) return;

  entry.row.AlreadyMatched = AlreadyImported.UserImported;
  controller.showMessage("Virement importé avec succès.");
  emit("validated", entry.idDossier);
}
</script>
