trigger L2ChBeforeRun on L2ChBefore__c (before delete, before update) {
    L2Ch.seen((Trigger.isBefore ? 'B' : 'A') + (Trigger.isInsert ? 'I' : Trigger.isUpdate ? 'U' : Trigger.isDelete ? 'D' : 'N'), Trigger.isDelete ? Trigger.old : Trigger.new, Trigger.size);
}
