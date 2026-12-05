# TaskSimple


## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**id** | **number** |  | [default to undefined]
**username** | **string** |  | [default to undefined]
**createTime** | **number** |  | [default to undefined]
**runner** | **string** | Runner that took the task; empty while the task is pending | [optional] [default to undefined]
**selectedRunner** | **string** | Runner chosen when the task was submitted, the only one that may take it; empty: any runner | [optional] [default to undefined]

## Example

```typescript
import { TaskSimple } from './api';

const instance: TaskSimple = {
    id,
    username,
    createTime,
    runner,
    selectedRunner,
};
```

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
